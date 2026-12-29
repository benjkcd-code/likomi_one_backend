package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

func addClassFeedAlertTx(
	ctx context.Context,
	tx pgx.Tx,
	classID, entityID pgtype.UUID,
	alertType, message string,
	availableAt *time.Time,
) error {
	switch alertType {
	case "note", "chapter", "document", "homework", "assessment",
		"announcement", "room_change", "schedule_change":
	default:
		return fmt.Errorf("type d’alerte du flux élève invalide: %q", alertType)
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return fmt.Errorf("message d’alerte du flux élève vide")
	}
	var availableAtValue any
	if availableAt != nil {
		availableAtValue = *availableAt
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(645213, 1)`); err != nil {
		return fmt.Errorf("verrouiller le curseur des alertes élève: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO class_feed_alerts (
			class_id, entity_id, type, message, available_at
		)
		VALUES ($1, $2, $3, $4, COALESCE($5::timestamptz, now()))
	`, classID, entityID, alertType, message, availableAtValue); err != nil {
		return fmt.Errorf("enregistrer une alerte du flux élève: %w", err)
	}
	return nil
}

func touchClassFeedVersionTx(
	ctx context.Context,
	tx pgx.Tx,
	classID pgtype.UUID,
	scope string,
) error {
	switch scope {
	case application.FeedScopeNotes,
		application.FeedScopeDocuments,
		application.FeedScopeChapters,
		application.FeedScopeAgenda:
	default:
		return application.ErrStudentFeedUnavailable
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO class_feed_versions (class_id, scope, revision, updated_at)
		VALUES ($1, $2, 1, now())
		ON CONFLICT (class_id, scope) DO UPDATE
		SET revision = class_feed_versions.revision + 1,
		    updated_at = now()
	`, classID, scope)
	return err
}

func listRemovedSyllabusChaptersTx(
	ctx context.Context,
	tx pgx.Tx,
	subjectID pgtype.UUID,
	keepCount int,
) ([]pgtype.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM syllabus_chapters
		WHERE class_subject_id = $1 AND sort_order >= $2
	`, subjectID, keepCount)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]pgtype.UUID, 0)
	for rows.Next() {
		var id pgtype.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

func listSyllabusDocumentIDsTx(
	ctx context.Context,
	tx pgx.Tx,
	subjectID pgtype.UUID,
) ([]pgtype.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT syllabus_chapter_documents.document_id
		FROM syllabus_chapters
		JOIN syllabus_chapter_documents
		  ON syllabus_chapter_documents.chapter_id = syllabus_chapters.id
		WHERE syllabus_chapters.class_subject_id = $1
	`, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]pgtype.UUID, 0)
	for rows.Next() {
		var id pgtype.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

func syllabusDocumentReferencedInClassTx(
	ctx context.Context,
	tx pgx.Tx,
	classID, documentID pgtype.UUID,
) (bool, error) {
	var referenced bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM class_sac_documents
			WHERE class_id = $1 AND document_id = $2
			UNION ALL
			SELECT 1
			FROM sac_documents
			WHERE class_id = $1 AND id = $2
			UNION ALL
			SELECT 1
			FROM syllabus_chapter_documents
			JOIN syllabus_chapters
			  ON syllabus_chapters.id = syllabus_chapter_documents.chapter_id
			JOIN class_subjects
			  ON class_subjects.id = syllabus_chapters.class_subject_id
			WHERE class_subjects.class_id = $1
			  AND syllabus_chapter_documents.document_id = $2
		)
	`, classID, documentID).Scan(&referenced)
	if err != nil {
		return false, fmt.Errorf("vérifier les documents encore associés: %w", err)
	}
	return referenced, nil
}

func addClassFeedTombstoneTx(
	ctx context.Context,
	tx pgx.Tx,
	classID pgtype.UUID,
	scope string,
	entityID pgtype.UUID,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO class_feed_tombstones (class_id, scope, entity_id, deleted_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (class_id, scope, entity_id) DO UPDATE
		SET deleted_at = now()
	`, classID, scope, entityID)
	return err
}

func removeClassFeedTombstoneTx(
	ctx context.Context,
	tx pgx.Tx,
	classID pgtype.UUID,
	scope string,
	entityID pgtype.UUID,
) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM class_feed_tombstones
		WHERE class_id = $1 AND scope = $2 AND entity_id = $3
	`, classID, scope, entityID)
	return err
}

func touchSacDocumentClassesTx(
	ctx context.Context,
	tx pgx.Tx,
	documentID pgtype.UUID,
) error {
	rows, err := tx.Query(ctx, `
		SELECT class_id
		FROM sac_documents
		WHERE id = $1 AND class_id IS NOT NULL
		UNION
		SELECT class_id
		FROM class_sac_documents
		WHERE document_id = $1
		UNION
		SELECT class_subjects.class_id
		FROM syllabus_chapter_documents
		JOIN syllabus_chapters
		  ON syllabus_chapters.id = syllabus_chapter_documents.chapter_id
		JOIN class_subjects
		  ON class_subjects.id = syllabus_chapters.class_subject_id
		WHERE syllabus_chapter_documents.document_id = $1
	`, documentID)
	if err != nil {
		return err
	}
	defer rows.Close()
	classIDs := make([]pgtype.UUID, 0)
	for rows.Next() {
		var classID pgtype.UUID
		if err := rows.Scan(&classID); err != nil {
			return err
		}
		classIDs = append(classIDs, classID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, classID := range classIDs {
		if err := touchClassFeedVersionTx(
			ctx,
			tx,
			classID,
			application.FeedScopeDocuments,
		); err != nil {
			return err
		}
	}
	return nil
}

func addSacDocumentTombstonesTx(
	ctx context.Context,
	tx pgx.Tx,
	documentID pgtype.UUID,
) error {
	rows, err := tx.Query(ctx, `
		SELECT class_id
		FROM sac_documents
		WHERE id = $1 AND class_id IS NOT NULL
		UNION
		SELECT class_id
		FROM class_sac_documents
		WHERE document_id = $1
		UNION
		SELECT class_subjects.class_id
		FROM syllabus_chapter_documents
		JOIN syllabus_chapters
		  ON syllabus_chapters.id = syllabus_chapter_documents.chapter_id
		JOIN class_subjects
		  ON class_subjects.id = syllabus_chapters.class_subject_id
		WHERE syllabus_chapter_documents.document_id = $1
	`, documentID)
	if err != nil {
		return err
	}
	defer rows.Close()
	classIDs := make([]pgtype.UUID, 0)
	for rows.Next() {
		var classID pgtype.UUID
		if err := rows.Scan(&classID); err != nil {
			return err
		}
		classIDs = append(classIDs, classID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, classID := range classIDs {
		if err := touchClassFeedVersionTx(
			ctx,
			tx,
			classID,
			application.FeedScopeDocuments,
		); err != nil {
			return err
		}
		if err := addClassFeedTombstoneTx(
			ctx,
			tx,
			classID,
			application.FeedScopeDocuments,
			documentID,
		); err != nil {
			return err
		}
	}
	return nil
}

func listUnsyncedSacDocumentClassesTx(
	ctx context.Context,
	tx pgx.Tx,
	ownerID pgtype.UUID,
) ([]pgtype.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT class_id
		FROM sac_documents
		WHERE owner_user_id = $1 AND synced_at IS NULL AND class_id IS NOT NULL
		UNION
		SELECT class_sac_documents.class_id
		FROM class_sac_documents
		JOIN sac_documents ON sac_documents.id = class_sac_documents.document_id
		WHERE sac_documents.owner_user_id = $1 AND sac_documents.synced_at IS NULL
		UNION
		SELECT class_subjects.class_id
		FROM syllabus_chapter_documents
		JOIN sac_documents ON sac_documents.id = syllabus_chapter_documents.document_id
		JOIN syllabus_chapters
		  ON syllabus_chapters.id = syllabus_chapter_documents.chapter_id
		JOIN class_subjects
		  ON class_subjects.id = syllabus_chapters.class_subject_id
		WHERE sac_documents.owner_user_id = $1 AND sac_documents.synced_at IS NULL
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	classIDs := make([]pgtype.UUID, 0)
	for rows.Next() {
		var classID pgtype.UUID
		if err := rows.Scan(&classID); err != nil {
			return nil, err
		}
		classIDs = append(classIDs, classID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return classIDs, nil
}
