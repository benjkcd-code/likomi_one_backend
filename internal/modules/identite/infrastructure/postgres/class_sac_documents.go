package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *Repository) ListTeacherClassSacDocumentIDs(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
) ([]string, error) {
	teacherUUID, classUUID, err := teacherClassSacDocumentIDs(teacherID, classID)
	if err != nil {
		return nil, err
	}
	allowed, err := r.queries.TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("vérifier le droit de lire les documents de classe: %w", err)
	}
	if !allowed {
		return nil, application.ErrAgendaClassNotAssigned
	}

	rows, err := r.queries.ListTeacherClassSacDocumentIDs(
		ctx,
		genere.ListTeacherClassSacDocumentIDsParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("lister les documents associés à la classe: %w", err)
	}
	documentIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		documentID, err := uuidString(row)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du document de classe: %w", err)
		}
		documentIDs = append(documentIDs, documentID)
	}
	return documentIDs, nil
}

func (r *Repository) ReplaceTeacherClassSacDocuments(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
	documentIDs []string,
) error {
	teacherUUID, classUUID, err := teacherClassSacDocumentIDs(teacherID, classID)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction des documents de classe: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	allowed, err := queries.TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("vérifier le droit de modifier les documents de classe: %w", err)
	}
	if !allowed {
		return application.ErrAgendaClassNotAssigned
	}

	rows, err := tx.Query(ctx, `
		SELECT document_id, class_subject_id
		FROM class_sac_documents
		WHERE class_id = $1 AND teacher_user_id = $2
	`, classUUID, teacherUUID)
	if err != nil {
		return fmt.Errorf("lire les matières des documents associés: %w", err)
	}
	subjectIDs := make(map[string]pgtype.UUID)
	oldDocumentIDs := make(map[pgtype.UUID]struct{})
	for rows.Next() {
		var documentUUID pgtype.UUID
		var subjectUUID pgtype.UUID
		if err := rows.Scan(&documentUUID, &subjectUUID); err != nil {
			rows.Close()
			return fmt.Errorf("lire la matière d'un document associé: %w", err)
		}
		oldDocumentIDs[documentUUID] = struct{}{}
		if subjectUUID.Valid {
			documentID, err := uuidString(documentUUID)
			if err != nil {
				rows.Close()
				return fmt.Errorf("convertir l'identifiant d'un document associé: %w", err)
			}
			subjectIDs[documentID] = subjectUUID
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("parcourir les matières des documents associés: %w", err)
	}
	rows.Close()
	newDocumentIDs := make(map[pgtype.UUID]struct{}, len(documentIDs))
	for _, id := range documentIDs {
		documentUUID, err := uuidValue(id)
		if err != nil {
			return application.ErrInvalidSacDocument
		}
		newDocumentIDs[documentUUID] = struct{}{}
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM class_sac_documents
		WHERE class_id = $1 AND teacher_user_id = $2
	`, classUUID, teacherUUID); err != nil {
		return fmt.Errorf("remplacer les documents associés à la classe: %w", err)
	}
	for sortOrder, id := range documentIDs {
		documentUUID, err := uuidValue(id)
		if err != nil {
			return application.ErrInvalidSacDocument
		}
		subjectUUID := subjectIDs[strings.ToLower(id)]
		result, err := tx.Exec(ctx, `
			INSERT INTO class_sac_documents (
				class_id, teacher_user_id, document_id, class_subject_id, sort_order
			)
			SELECT $1, $2, sac_documents.id, $4, $5
			FROM sac_documents
			WHERE sac_documents.id = $3
			  AND sac_documents.owner_user_id = $2
		`, classUUID, teacherUUID, documentUUID, subjectUUID, sortOrder)
		if err != nil {
			return fmt.Errorf("associer un document à la classe: %w", err)
		}
		if result.RowsAffected() == 0 {
			return application.ErrSacDocumentNotFound
		}
		if err := removeClassFeedTombstoneTx(
			ctx,
			tx,
			classUUID,
			application.FeedScopeDocuments,
			documentUUID,
		); err != nil {
			return fmt.Errorf("réactiver un document de classe: %w", err)
		}
	}
	for documentUUID := range oldDocumentIDs {
		if _, remains := newDocumentIDs[documentUUID]; remains {
			continue
		}
		referenced, err := syllabusDocumentReferencedInClassTx(ctx, tx, classUUID, documentUUID)
		if err != nil {
			return err
		}
		if !referenced {
			if err := addClassFeedTombstoneTx(
				ctx,
				tx,
				classUUID,
				application.FeedScopeDocuments,
				documentUUID,
			); err != nil {
				return fmt.Errorf("enregistrer le retrait d'un document de classe: %w", err)
			}
		}
	}
	if err := touchClassFeedVersionTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeDocuments,
	); err != nil {
		return fmt.Errorf("incrémenter la révision des documents: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider les documents associés à la classe: %w", err)
	}
	return nil
}

func (r *Repository) ReplaceTeacherClassSubjectSacDocumentIDs(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, subjectID string,
	documentIDs []string,
) error {
	teacherUUID, classUUID, err := teacherClassSacDocumentIDs(teacherID, classID)
	if err != nil {
		return err
	}
	subjectUUID, err := uuidValue(subjectID)
	if err != nil {
		return application.ErrInvalidSacDocument
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction des documents de matière: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	allowed, err := queries.TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("vérifier le droit de modifier les documents de matière: %w", err)
	}
	if !allowed {
		return application.ErrAgendaClassNotAssigned
	}
	var subjectExists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM class_subjects
			WHERE id = $1 AND class_id = $2
		)
	`, subjectUUID, classUUID).Scan(&subjectExists); err != nil {
		return fmt.Errorf("vérifier la matière des documents: %w", err)
	}
	if !subjectExists {
		return application.ErrInvalidSacDocument
	}

	if _, err := tx.Exec(ctx, `
		UPDATE class_sac_documents
		SET class_subject_id = NULL
		WHERE class_id = $1 AND teacher_user_id = $2 AND class_subject_id = $3
	`, classUUID, teacherUUID, subjectUUID); err != nil {
		return fmt.Errorf("remplacer les documents de la matière: %w", err)
	}
	for _, id := range documentIDs {
		documentUUID, err := uuidValue(id)
		if err != nil {
			return application.ErrInvalidSacDocument
		}
		result, err := tx.Exec(ctx, `
			INSERT INTO class_sac_documents (
				class_id, teacher_user_id, document_id, class_subject_id, sort_order
			)
			SELECT
				$1, $2, sac_documents.id, $3,
				COALESCE((
					SELECT MAX(existing.sort_order) + 1
					FROM class_sac_documents AS existing
					WHERE existing.class_id = $1
					  AND existing.teacher_user_id = $2
				), 0)
			FROM sac_documents
			WHERE sac_documents.id = $4
			  AND sac_documents.owner_user_id = $2
			  AND (
				sac_documents.class_id = $1
				OR EXISTS (
					SELECT 1
					FROM class_sac_documents AS attached
					WHERE attached.class_id = $1
					  AND attached.teacher_user_id = $2
					  AND attached.document_id = sac_documents.id
				)
			  )
			ON CONFLICT (class_id, teacher_user_id, document_id)
			DO UPDATE SET class_subject_id = EXCLUDED.class_subject_id
		`, classUUID, teacherUUID, subjectUUID, documentUUID)
		if err != nil {
			return fmt.Errorf("associer un fichier à la matière: %w", err)
		}
		if result.RowsAffected() == 0 {
			return application.ErrSacDocumentNotFound
		}
	}
	if err := touchClassFeedVersionTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeDocuments,
	); err != nil {
		return fmt.Errorf("incrémenter la révision des documents de matière: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider les documents de la matière: %w", err)
	}
	return nil
}

func teacherClassSacDocumentIDs(
	teacherID domaine.UserID,
	classID string,
) (teacherUUID, classUUID pgtype.UUID, err error) {
	teacherUUID, err = uuidValue(teacherID.String())
	if err != nil {
		return teacherUUID, classUUID, err
	}
	classUUID, err = uuidValue(classID)
	if err != nil {
		return teacherUUID, classUUID, application.ErrInvalidSacDocument
	}
	return teacherUUID, classUUID, nil
}
