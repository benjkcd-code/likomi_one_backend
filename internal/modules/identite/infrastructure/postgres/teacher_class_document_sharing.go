package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *Repository) ReadTeacherClassDocumentSharingSettings(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
) (application.TeacherClassDocumentSharingSettings, error) {
	teacherUUID, classUUID, err := teacherClassSacDocumentIDs(teacherID, classID)
	if err != nil {
		return application.TeacherClassDocumentSharingSettings{}, application.ErrInvalidDocumentSharingSettings
	}
	allowed, err := r.queries.TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return application.TeacherClassDocumentSharingSettings{}, fmt.Errorf(
			"vérifier le droit de lire les préférences de partage: %w", err,
		)
	}
	if !allowed {
		return application.TeacherClassDocumentSharingSettings{}, application.ErrAgendaClassNotAssigned
	}

	var subjectUUID pgtype.UUID
	defaultDuration := 24
	settings := application.TeacherClassDocumentSharingSettings{
		TargetStudents:   true,
		TargetStudentIDs: []string{},
		DurationHours:    &defaultDuration,
	}
	var durationHours pgtype.Int4
	err = r.pool.QueryRow(ctx, `
		SELECT subject_id, message, target_students, target_student_ids,
		       target_parents, duration_hours
		FROM teacher_class_document_sharing_settings
		WHERE class_id = $1 AND teacher_user_id = $2
	`, classUUID, teacherUUID).Scan(
		&subjectUUID,
		&settings.Message,
		&settings.TargetStudents,
		&settings.TargetStudentIDs,
		&settings.TargetParents,
		&durationHours,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return application.TeacherClassDocumentSharingSettings{}, fmt.Errorf(
			"lire les préférences de partage des documents: %w", err,
		)
	}
	if subjectUUID.Valid {
		subjectID, err := uuidString(subjectUUID)
		if err != nil {
			return application.TeacherClassDocumentSharingSettings{}, fmt.Errorf(
				"convertir l'identifiant de la matière des préférences: %w", err,
			)
		}
		settings.SubjectID = &subjectID
	}
	if settings.TargetStudentIDs == nil {
		settings.TargetStudentIDs = []string{}
	}
	settings.DurationHours = nil
	if durationHours.Valid {
		value := int(durationHours.Int32)
		settings.DurationHours = &value
	}
	return settings, nil
}

func (r *Repository) SaveTeacherClassDocumentSharingSettings(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
	settings application.TeacherClassDocumentSharingSettings,
) error {
	teacherUUID, classUUID, err := teacherClassSacDocumentIDs(teacherID, classID)
	if err != nil {
		return application.ErrInvalidDocumentSharingSettings
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction des préférences de partage: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	allowed, err := r.queries.WithTx(tx).TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("vérifier le droit de modifier les préférences de partage: %w", err)
	}
	if !allowed {
		return application.ErrAgendaClassNotAssigned
	}

	var subjectUUID pgtype.UUID
	if settings.SubjectID != nil {
		subjectUUID, err = uuidValue(*settings.SubjectID)
		if err != nil {
			return application.ErrInvalidDocumentSharingSettings
		}
		var subjectExists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM class_subjects
				WHERE id = $1 AND class_id = $2
			)
		`, subjectUUID, classUUID).Scan(&subjectExists); err != nil {
			return fmt.Errorf("vérifier la matière des préférences de partage: %w", err)
		}
		if !subjectExists {
			return application.ErrInvalidDocumentSharingSettings
		}
	}

	studentUUIDs := make([]pgtype.UUID, 0, len(settings.TargetStudentIDs))
	for _, studentID := range settings.TargetStudentIDs {
		studentUUID, err := uuidValue(studentID)
		if err != nil {
			return application.ErrInvalidDocumentSharingSettings
		}
		studentUUIDs = append(studentUUIDs, studentUUID)
	}
	durationHours := pgtype.Int4{}
	if settings.DurationHours != nil {
		durationHours = pgtype.Int4{
			Int32: int32(*settings.DurationHours),
			Valid: true,
		}
	}
	if len(studentUUIDs) > 0 {
		var activeStudentCount int64
		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM class_memberships
			WHERE class_id = $1
			  AND student_user_id = ANY($2::uuid[])
			  AND status = 'active'
		`, classUUID, studentUUIDs).Scan(&activeStudentCount); err != nil {
			return fmt.Errorf("vérifier les élèves sélectionnés pour le partage: %w", err)
		}
		if activeStudentCount != int64(len(studentUUIDs)) {
			return application.ErrInvalidDocumentSharingSettings
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO teacher_class_document_sharing_settings (
			class_id, teacher_user_id, subject_id, message, target_student_ids,
			target_students, target_parents, duration_hours
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (class_id, teacher_user_id)
		DO UPDATE SET
			subject_id = EXCLUDED.subject_id,
			message = EXCLUDED.message,
			target_student_ids = EXCLUDED.target_student_ids,
			target_students = EXCLUDED.target_students,
			target_parents = EXCLUDED.target_parents,
			duration_hours = EXCLUDED.duration_hours,
			updated_at = now()
	`, classUUID, teacherUUID, subjectUUID, settings.Message, studentUUIDs,
		settings.TargetStudents, settings.TargetParents, durationHours)
	if err != nil {
		return fmt.Errorf("enregistrer les préférences de partage des documents: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider les préférences de partage des documents: %w", err)
	}
	return nil
}
