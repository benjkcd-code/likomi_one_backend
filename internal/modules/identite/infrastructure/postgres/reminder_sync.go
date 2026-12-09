package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

func (r *Repository) PushReminderOperations(
	ctx context.Context,
	userID string,
	operations []application.ReminderSyncOperation,
) ([]application.ReminderSyncResult, int64, error) {
	ownerUUID, err := uuidValue(userID)
	if err != nil {
		return nil, 0, fmt.Errorf("convertir l'identifiant du propriétaire des rappels: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("ouvrir la transaction de synchronisation des rappels: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO sync_user_cursors (user_id, cursor)
		VALUES ($1, 0)
		ON CONFLICT (user_id) DO NOTHING
	`, ownerUUID); err != nil {
		return nil, 0, fmt.Errorf("initialiser le curseur de synchronisation: %w", err)
	}
	var lockedCursor int64
	if err := tx.QueryRow(ctx, `
		SELECT cursor FROM sync_user_cursors WHERE user_id = $1 FOR UPDATE
	`, ownerUUID).Scan(&lockedCursor); err != nil {
		return nil, 0, fmt.Errorf("verrouiller le curseur de synchronisation: %w", err)
	}

	results := make([]application.ReminderSyncResult, 0, len(operations))
	for _, operation := range operations {
		result, err := pushReminderOperation(ctx, tx, ownerUUID, operation)
		if err != nil {
			return nil, 0, err
		}
		results = append(results, result)
	}

	var cursor int64
	if err := tx.QueryRow(ctx, `
		SELECT cursor FROM sync_user_cursors WHERE user_id = $1
	`, ownerUUID).Scan(&cursor); err != nil {
		return nil, 0, fmt.Errorf("lire le curseur de synchronisation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, fmt.Errorf("valider la synchronisation des rappels: %w", err)
	}
	return results, cursor, nil
}

func pushReminderOperation(
	ctx context.Context,
	tx pgx.Tx,
	ownerUUID pgtype.UUID,
	operation application.ReminderSyncOperation,
) (application.ReminderSyncResult, error) {
	operationUUID, err := uuidValue(operation.OperationID)
	if err != nil {
		return application.ReminderSyncResult{}, application.ErrInvalidReminderSync
	}

	requestHash, err := hashReminderSyncOperation(operation)
	if err != nil {
		return application.ReminderSyncResult{}, fmt.Errorf("calculer l'empreinte de l'opération: %w", err)
	}
	var receipt []byte
	var storedRequestHash []byte
	err = tx.QueryRow(ctx, `
		SELECT response, request_hash
		FROM sync_operation_receipts
		WHERE user_id = $1 AND operation_id = $2
	`, ownerUUID, operationUUID).Scan(&receipt, &storedRequestHash)
	if err == nil {
		if string(storedRequestHash) != string(requestHash[:]) {
			return application.ReminderSyncResult{}, application.ErrReminderSyncOperationIDReused
		}
		var result application.ReminderSyncResult
		if err := json.Unmarshal(receipt, &result); err != nil {
			return application.ReminderSyncResult{}, fmt.Errorf("décoder le reçu de synchronisation: %w", err)
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return application.ReminderSyncResult{}, fmt.Errorf("lire le reçu de synchronisation: %w", err)
	}

	var current application.SyncedReminder
	err = tx.QueryRow(ctx, `
		SELECT id::text, client_id, title, remind_at, done, version, updated_at, deleted_at
		FROM reminders
		WHERE user_id = $1 AND client_id = $2
		FOR UPDATE
	`, ownerUUID, operation.ClientID).Scan(
		&current.ID,
		&current.ClientID,
		&current.Title,
		&current.RemindAt,
		&current.Done,
		&current.Version,
		&current.UpdatedAt,
		&current.DeletedAt,
	)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return application.ReminderSyncResult{}, fmt.Errorf("lire le rappel à synchroniser: %w", err)
	}

	result := application.ReminderSyncResult{
		OperationID: operation.OperationID,
		Status:      "applied",
	}
	if (!exists && operation.BaseVersion != 0) ||
		(exists && current.Version != operation.BaseVersion) {
		result.Status = "conflict"
		if exists {
			result.Reminder = &current
		}
		return storeReminderReceipt(ctx, tx, ownerUUID, operationUUID, requestHash, result)
	}

	if operation.Kind == "delete" && !exists {
		return storeReminderReceipt(ctx, tx, ownerUUID, operationUUID, requestHash, result)
	}

	var saved application.SyncedReminder
	switch operation.Kind {
	case "upsert":
		if exists {
			err = tx.QueryRow(ctx, `
				UPDATE reminders
				SET title = $3,
				    remind_at = $4,
				    done = $5,
				    version = version + 1,
				    deleted_at = NULL,
				    updated_at = now()
				WHERE user_id = $1 AND client_id = $2
				RETURNING id::text, client_id, title, remind_at, done, version, updated_at, deleted_at
			`, ownerUUID, operation.ClientID, operation.Title, operation.RemindAt, operation.Done).Scan(
				&saved.ID,
				&saved.ClientID,
				&saved.Title,
				&saved.RemindAt,
				&saved.Done,
				&saved.Version,
				&saved.UpdatedAt,
				&saved.DeletedAt,
			)
		} else {
			err = tx.QueryRow(ctx, `
				INSERT INTO reminders (user_id, client_id, title, remind_at, done)
				VALUES ($1, $2, $3, $4, $5)
				RETURNING id::text, client_id, title, remind_at, done, version, updated_at, deleted_at
			`, ownerUUID, operation.ClientID, operation.Title, operation.RemindAt, operation.Done).Scan(
				&saved.ID,
				&saved.ClientID,
				&saved.Title,
				&saved.RemindAt,
				&saved.Done,
				&saved.Version,
				&saved.UpdatedAt,
				&saved.DeletedAt,
			)
		}
	case "delete":
		err = tx.QueryRow(ctx, `
			UPDATE reminders
			SET deleted_at = now(),
			    updated_at = now(),
			    version = version + 1
			WHERE user_id = $1 AND client_id = $2
			RETURNING id::text, client_id, title, remind_at, done, version, updated_at, deleted_at
		`, ownerUUID, operation.ClientID).Scan(
			&saved.ID,
			&saved.ClientID,
			&saved.Title,
			&saved.RemindAt,
			&saved.Done,
			&saved.Version,
			&saved.UpdatedAt,
			&saved.DeletedAt,
		)
	default:
		return application.ReminderSyncResult{}, application.ErrInvalidReminderSync
	}
	if err != nil {
		return application.ReminderSyncResult{}, fmt.Errorf("appliquer l'opération de rappel: %w", err)
	}

	cursor, err := incrementUserCursor(ctx, tx, ownerUUID)
	if err != nil {
		return application.ReminderSyncResult{}, err
	}
	payload, err := json.Marshal(saved)
	if err != nil {
		return application.ReminderSyncResult{}, fmt.Errorf("encoder le rappel synchronisé: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO sync_changes (
			user_id, cursor, entity_type, entity_id, operation, version, payload
		)
		VALUES ($1, $2, 'reminder', $3, $4, $5, $6)
	`, ownerUUID, cursor, saved.ID, operation.Kind, saved.Version, payload); err != nil {
		return application.ReminderSyncResult{}, fmt.Errorf("enregistrer le changement du rappel: %w", err)
	}
	result.Reminder = &saved
	return storeReminderReceipt(ctx, tx, ownerUUID, operationUUID, requestHash, result)
}

func storeReminderReceipt(
	ctx context.Context,
	tx pgx.Tx,
	ownerUUID pgtype.UUID,
	operationUUID pgtype.UUID,
	requestHash [sha256.Size]byte,
	result application.ReminderSyncResult,
) (application.ReminderSyncResult, error) {
	body, err := json.Marshal(result)
	if err != nil {
		return application.ReminderSyncResult{}, fmt.Errorf("encoder le reçu de synchronisation: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO sync_operation_receipts (user_id, operation_id, request_hash, response)
		VALUES ($1, $2, $3, $4)
	`, ownerUUID, operationUUID, requestHash[:], body); err != nil {
		return application.ReminderSyncResult{}, fmt.Errorf("enregistrer le reçu de synchronisation: %w", err)
	}
	return result, nil
}

func hashReminderSyncOperation(operation application.ReminderSyncOperation) ([sha256.Size]byte, error) {
	canonical := struct {
		ClientID    string    `json:"client_id"`
		Kind        string    `json:"operation"`
		BaseVersion int32     `json:"base_version"`
		Title       string    `json:"title"`
		RemindAt    time.Time `json:"remind_at"`
		Done        bool      `json:"done"`
	}{
		ClientID: operation.ClientID, Kind: operation.Kind, BaseVersion: operation.BaseVersion,
		Title: operation.Title, RemindAt: operation.RemindAt.UTC(), Done: operation.Done,
	}
	body, err := json.Marshal(canonical)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(body), nil
}

func incrementUserCursor(ctx context.Context, tx pgx.Tx, userUUID pgtype.UUID) (int64, error) {
	var cursor int64
	if err := tx.QueryRow(ctx, `
		UPDATE sync_user_cursors
		SET cursor = cursor + 1
		WHERE user_id = $1
		RETURNING cursor
	`, userUUID).Scan(&cursor); err != nil {
		return 0, fmt.Errorf("avancer le curseur de synchronisation: %w", err)
	}
	return cursor, nil
}

func (r *Repository) PullReminderChanges(
	ctx context.Context,
	userID string,
	afterCursor int64,
	limit int,
) ([]application.ReminderSyncChange, int64, error) {
	ownerUUID, err := uuidValue(userID)
	if err != nil {
		return nil, 0, fmt.Errorf("convertir l'identifiant du propriétaire des rappels: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT cursor, operation, payload
		FROM sync_changes
		WHERE user_id = $1 AND entity_type = 'reminder' AND cursor > $2
		ORDER BY cursor
		LIMIT $3
	`, ownerUUID, afterCursor, limit+1)
	if err != nil {
		return nil, 0, fmt.Errorf("lire les changements de rappels: %w", err)
	}
	defer rows.Close()

	changes := make([]application.ReminderSyncChange, 0, limit)
	var nextCursor = afterCursor
	for rows.Next() {
		var change application.ReminderSyncChange
		var payload []byte
		if err := rows.Scan(&change.Cursor, &change.Operation, &payload); err != nil {
			return nil, 0, fmt.Errorf("lire un changement de rappel: %w", err)
		}
		if len(changes) == limit {
			break
		}
		if err := json.Unmarshal(payload, &change.Reminder); err != nil {
			return nil, 0, fmt.Errorf("décoder un changement de rappel: %w", err)
		}
		changes = append(changes, change)
		nextCursor = change.Cursor
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("parcourir les changements de rappels: %w", err)
	}
	return changes, nextCursor, nil
}
