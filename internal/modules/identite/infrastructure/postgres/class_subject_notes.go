package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var _ application.TeacherClassSubjectNoteWriter = (*Repository)(nil)
var _ application.StudentSharedClassSubjectNoteReader = (*Repository)(nil)

func (r *Repository) SaveTeacherClassSubjectNote(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, subjectID, content string,
) error {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return application.ErrTeacherCourseNotFound
	}
	subjectUUID, err := uuidValue(subjectID)
	if err != nil {
		return application.ErrTeacherCourseNotFound
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction de la note partagée: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var previousContent string
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE((
			SELECT content
			FROM class_subject_notes
			WHERE class_subject_id = $1
		), '')
	`, subjectUUID).Scan(&previousContent); err != nil {
		return fmt.Errorf("lire la note partagée précédente: %w", err)
	}

	result, err := tx.Exec(ctx, `
		INSERT INTO class_subject_notes (
			class_subject_id, updated_by, content, created_at, updated_at
		)
		SELECT class_subjects.id, $3, $4, now(), now()
		FROM class_subjects
		WHERE class_subjects.id = $2
		  AND class_subjects.class_id = $1
		  AND (
		      class_subjects.teacher_user_id = $3
		      OR EXISTS (
		          SELECT 1
		          FROM class_teachers
		          WHERE class_teachers.class_id = class_subjects.class_id
		            AND class_teachers.teacher_user_id = $3
		      )
		  )
		ON CONFLICT (class_subject_id) DO UPDATE
		SET updated_by = EXCLUDED.updated_by,
		    content = EXCLUDED.content,
		    updated_at = now()
	`, classUUID, subjectUUID, teacherUUID, strings.TrimSpace(content))
	if err != nil {
		return fmt.Errorf("enregistrer la note partagée de matière: %w", err)
	}
	if result.RowsAffected() == 0 {
		return application.ErrTeacherCourseNotFound
	}
	if strings.TrimSpace(content) == "" {
		if err := addClassFeedTombstoneTx(
			ctx,
			tx,
			classUUID,
			application.FeedScopeNotes,
			subjectUUID,
		); err != nil {
			return fmt.Errorf("enregistrer la suppression de la note partagée: %w", err)
		}
	} else if err := removeClassFeedTombstoneTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeNotes,
		subjectUUID,
	); err != nil {
		return fmt.Errorf("réactiver la note partagée: %w", err)
	}
	if strings.TrimSpace(content) != "" &&
		strings.TrimSpace(content) != strings.TrimSpace(previousContent) {
		var subjectName string
		if err := tx.QueryRow(ctx, `
			SELECT name
			FROM class_subjects
			WHERE id = $1 AND class_id = $2
		`, subjectUUID, classUUID).Scan(&subjectName); err != nil {
			return fmt.Errorf("lire la matière de la note partagée: %w", err)
		}
		if err := addClassFeedAlertTx(
			ctx,
			tx,
			classUUID,
			subjectUUID,
			"note",
			"Une note de "+subjectName+" a été mise à jour.",
			nil,
		); err != nil {
			return err
		}
	}
	if err := touchClassFeedVersionTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeNotes,
	); err != nil {
		return fmt.Errorf("incrémenter la révision des notes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider la note partagée: %w", err)
	}
	return nil
}

func (r *Repository) ListStudentSharedClassSubjectNotes(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.SharedClassSubjectNote, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			class_subject_notes.class_subject_id::text,
			classes.id::text,
			classes.name,
			class_subjects.name,
			COALESCE(
				NULLIF(BTRIM(CONCAT_WS(
					' ',
					updated_by.first_name,
					updated_by.last_name
				)), ''),
				''
			),
			class_subject_notes.content,
			class_subject_notes.updated_at
		FROM class_subject_notes
		JOIN class_subjects
		  ON class_subjects.id = class_subject_notes.class_subject_id
		JOIN classes ON classes.id = class_subjects.class_id
		JOIN class_memberships
		  ON class_memberships.class_id = class_subjects.class_id
		 AND class_memberships.student_user_id = $1
		 AND class_memberships.status = 'active'
		JOIN users AS updated_by
		  ON updated_by.id = class_subject_notes.updated_by
		WHERE BTRIM(class_subject_notes.content) <> ''
		ORDER BY class_subject_notes.updated_at DESC, class_subjects.name
	`, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les notes de matière partagées à l'élève: %w", err)
	}
	defer rows.Close()

	notes := make([]application.SharedClassSubjectNote, 0)
	for rows.Next() {
		var note application.SharedClassSubjectNote
		if err := rows.Scan(
			&note.ClassSubjectID,
			&note.ClassID,
			&note.ClassName,
			&note.Subject,
			&note.Teacher,
			&note.Content,
			&note.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("lire une note de matière partagée: %w", err)
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("parcourir les notes de matière partagées: %w", err)
	}
	return notes, nil
}
