package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amarie/likomi-one-backend/internal/modules/famille/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/famille/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *genere.Queries
}

var _ application.ConsentRepository = (*Repository)(nil)

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, fmt.Errorf("le pool PostgreSQL est requis")
	}
	return &Repository{pool: pool, queries: genere.New(pool)}, nil
}

func (r *Repository) ReadStudentConsent(ctx context.Context, studentID string) (application.ConsentRecord, error) {
	id, err := uuidValue(studentID)
	if err != nil {
		return application.ConsentRecord{}, err
	}
	row, err := r.queries.GetStudentConsentState(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ConsentRecord{}, application.ErrConsentNotFound
	}
	if err != nil {
		return application.ConsentRecord{}, fmt.Errorf("lire le consentement de l'élève: %w", err)
	}
	record := application.ConsentRecord{HasVerifiedGuardian: row.HasVerifiedGuardian}
	if row.ID.Valid {
		record.ID = row.ID.String()
		record.Status = string(row.Status)
		record.RequestedAt = row.RequestedAt.Time
		if row.ExpiresAt.Valid {
			expiry := row.ExpiresAt.Time
			record.ExpiresAt = &expiry
		}
	}
	return record, nil
}

func (r *Repository) CreateOrRotateConsent(
	ctx context.Context,
	studentID string,
	tokenHash string,
	now time.Time,
	expiresAt time.Time,
) (string, error) {
	studentUUID, err := uuidValue(studentID)
	if err != nil {
		return "", err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("ouvrir la transaction de demande de consentement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedUser pgtype.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, studentUUID).Scan(&lockedUser); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", application.ErrConsentNotFound
		}
		return "", fmt.Errorf("verrouiller le compte élève: %w", err)
	}

	var currentID pgtype.UUID
	var currentStatus string
	var currentExpiry pgtype.Timestamptz
	err = tx.QueryRow(ctx, `
		SELECT id, status::text, expires_at
		FROM parental_consents
		WHERE child_user_id = $1
		  AND superseded_at IS NULL
		ORDER BY requested_at DESC, id DESC
		LIMIT 1
		FOR UPDATE
	`, studentUUID).Scan(&currentID, &currentStatus, &currentExpiry)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("lire la demande actuelle de consentement: %w", err)
	}
	if err == nil {
		switch currentStatus {
		case "accepted":
			return "", application.ErrConsentAlreadyGranted
		case "pending":
			if currentExpiry.Valid && currentExpiry.Time.After(now) {
				if _, err := tx.Exec(ctx, `
					UPDATE parental_consents
					SET invite_token_hash = $2, expires_at = $3
					WHERE id = $1
				`, currentID, tokenHash, expiresAt); err != nil {
					return "", fmt.Errorf("renouveler la référence de consentement: %w", err)
				}
				if err := tx.Commit(ctx); err != nil {
					return "", fmt.Errorf("valider la référence de consentement: %w", err)
				}
				return currentID.String(), nil
			}
			if _, err := tx.Exec(ctx, `
				UPDATE parental_consents
				SET superseded_at = $2
				WHERE id = $1
			`, currentID, now); err != nil {
				return "", fmt.Errorf("archiver la demande expirée: %w", err)
			}
		}
	}

	var consentID pgtype.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO parental_consents (
			child_user_id,
			parent_contact,
			status,
			invite_token_hash,
			requested_at,
			expires_at
		)
		VALUES ($1, NULL, 'pending', $2, $3, $4)
		RETURNING id
	`, studentUUID, tokenHash, now, expiresAt).Scan(&consentID); err != nil {
		return "", fmt.Errorf("enregistrer la demande de consentement: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("valider la demande de consentement: %w", err)
	}
	return consentID.String(), nil
}

func (r *Repository) ReadInvitation(ctx context.Context, tokenHash string) (application.Invitation, error) {
	row, err := r.queries.GetPublicConsentInvitation(ctx, pgtype.Text{String: tokenHash, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Invitation{}, application.ErrConsentNotFound
	}
	if err != nil {
		return application.Invitation{}, fmt.Errorf("lire la demande via sa référence: %w", err)
	}
	if !row.ExpiresAt.Valid {
		return application.Invitation{}, fmt.Errorf("expiration absente sur la demande de consentement")
	}
	status := consentStatus(row.Status)
	if status == "" {
		return application.Invitation{}, fmt.Errorf("statut PostgreSQL inconnu %q", row.Status)
	}
	return application.Invitation{
		ID:          row.ID.String(),
		FirstName:   row.FirstName,
		LastName:    row.LastName,
		Status:      status,
		RequestedAt: row.RequestedAt.Time,
		ExpiresAt:   row.ExpiresAt.Time,
	}, nil
}

func (r *Repository) DecideConsent(
	ctx context.Context,
	tokenHash string,
	parentID string,
	decision domaine.Decision,
	now time.Time,
) (application.DecisionResult, error) {
	parentUUID, err := uuidValue(parentID)
	if err != nil {
		return application.DecisionResult{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.DecisionResult{}, fmt.Errorf("ouvrir la transaction de décision parentale: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var consentID, childID, decisionParentID pgtype.UUID
	var status string
	var expiresAt, respondedAt pgtype.Timestamptz
	err = tx.QueryRow(ctx, `
		SELECT id, child_user_id, parent_user_id, status::text, expires_at, responded_at
		FROM parental_consents
		WHERE invite_token_hash = $1
		  AND superseded_at IS NULL
		FOR UPDATE
	`, tokenHash).Scan(&consentID, &childID, &decisionParentID, &status, &expiresAt, &respondedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.DecisionResult{}, application.ErrConsentNotFound
	}
	if err != nil {
		return application.DecisionResult{}, fmt.Errorf("verrouiller la demande de consentement: %w", err)
	}
	if !expiresAt.Valid || !expiresAt.Time.After(now) {
		return application.DecisionResult{}, application.ErrConsentExpired
	}

	targetStatus := string(decision)
	var relation pgtype.Text
	err = tx.QueryRow(ctx, `
		SELECT relation
		FROM parent_child_links
		WHERE parent_user_id = $1
		  AND child_user_id = $2
		  AND verified_at IS NOT NULL
		  AND verification_method IS NOT NULL
		FOR UPDATE
	`, parentUUID, childID).Scan(&relation)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.DecisionResult{}, application.ErrGuardianNotVerified
	}
	if err != nil {
		return application.DecisionResult{}, fmt.Errorf("vérifier le lien parent-enfant: %w", err)
	}

	if status == "accepted" || status == "refused" {
		if status != targetStatus {
			return application.DecisionResult{}, application.ErrConsentConflict
		}
		var decidedAt pgtype.Timestamptz
		var auditParentID pgtype.UUID
		err := tx.QueryRow(ctx, `
			SELECT parent_user_id, decided_at
			FROM parental_consent_decisions
			WHERE consent_id = $1
		`, consentID).Scan(&auditParentID, &decidedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			if respondedAt.Valid {
				decidedAt = respondedAt
			} else {
				decidedAt = pgtype.Timestamptz{Time: now, Valid: true}
			}
			auditParentID = decisionParentID
		} else if err != nil {
			return application.DecisionResult{}, fmt.Errorf("relire la décision parentale: %w", err)
		}
		if !auditParentID.Valid || auditParentID.String() != parentID {
			return application.DecisionResult{}, application.ErrConsentConflict
		}
		if err := tx.Commit(ctx); err != nil {
			return application.DecisionResult{}, fmt.Errorf("valider la décision idempotente: %w", err)
		}
		return application.DecisionResult{
			ID:        consentID.String(),
			Status:    consentStatus(status),
			DecidedAt: decidedAt.Time,
		}, nil
	}
	if status != "pending" {
		return application.DecisionResult{}, application.ErrConsentConflict
	}
	if _, err := tx.Exec(ctx, `
		UPDATE parental_consents
		SET status = $2::consent_status,
		    parent_user_id = $3,
		    relation = $4,
		    responded_at = $5
		WHERE id = $1
	`, consentID, targetStatus, parentUUID, relation, now); err != nil {
		return application.DecisionResult{}, fmt.Errorf("enregistrer la décision parentale: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO parental_consent_decisions (consent_id, parent_user_id, decision, decided_at)
		VALUES ($1, $2, $3, $4)
	`, consentID, parentUUID, targetStatus, now); err != nil {
		return application.DecisionResult{}, fmt.Errorf("historiser la décision parentale: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE parent_child_links
		SET consent_id = $3
		WHERE parent_user_id = $1 AND child_user_id = $2
	`, parentUUID, childID, consentID); err != nil {
		return application.DecisionResult{}, fmt.Errorf("associer la décision au lien parent-enfant: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return application.DecisionResult{}, fmt.Errorf("valider la décision parentale: %w", err)
	}

	return application.DecisionResult{
		ID:        consentID.String(),
		Status:    consentStatus(targetStatus),
		DecidedAt: now,
	}, nil
}

func uuidValue(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil || !id.Valid {
		return pgtype.UUID{}, domaine.ErrInvalidUserID
	}
	return id, nil
}

func consentStatus(value string) domaine.ConsentStatus {
	switch value {
	case "accepted":
		return domaine.ConsentApproved
	case "refused":
		return domaine.ConsentRejected
	case "pending":
		return domaine.ConsentPending
	case "not_my_child":
		return domaine.ConsentNotMyChild
	default:
		return ""
	}
}
