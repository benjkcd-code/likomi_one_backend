package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

func (r *Repository) SaveClassSyllabus(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, subjectID string,
	input application.NormalizedClassSyllabus,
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
		return fmt.Errorf("ouvrir la transaction du syllabus: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var autorise bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM class_subjects
			WHERE class_subjects.id = $1
			  AND class_subjects.class_id = $2
			  AND (
			      class_subjects.teacher_user_id = $3
			      OR EXISTS (
			          SELECT 1
			          FROM class_teachers
			          WHERE class_teachers.class_id = class_subjects.class_id
			            AND class_teachers.teacher_user_id = $3
			      )
			  )
		)
	`, subjectUUID, classUUID, teacherUUID).Scan(&autorise)
	if err != nil {
		return fmt.Errorf("vérifier le droit de modifier le syllabus: %w", err)
	}
	if !autorise {
		return application.ErrTeacherCourseNotFound
	}

	if _, err := tx.Exec(ctx, `
		UPDATE class_subjects
		SET schedule_configured = true
		WHERE id = $1 AND class_id = $2
	`, subjectUUID, classUUID); err != nil {
		return fmt.Errorf("marquer l'emploi du temps comme configuré: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM class_subject_schedule_slots WHERE class_subject_id = $1`,
		subjectUUID,
	); err != nil {
		return fmt.Errorf("remplacer les créneaux récurrents: %w", err)
	}
	for _, slot := range input.Slots {
		if _, err := tx.Exec(ctx, `
			INSERT INTO class_subject_schedule_slots
				(class_subject_id, weekday, time_label, room)
			VALUES ($1, $2, $3, $4)
		`, subjectUUID, slot.Weekday, slot.Time, slot.Room); err != nil {
			return fmt.Errorf("enregistrer un créneau récurrent: %w", err)
		}
	}

	for sortOrder, chapter := range input.Chapters {
		var chapterUUID pgtype.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO syllabus_chapters (
				class_subject_id, title, first_page, last_page,
				page_label, note, sort_order, weekday, scheduled_on
			)
			VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8,
				COALESCE(
					$9::date,
					timezone('Africa/Brazzaville', now())::date
						+ (
							($8::smallint)::integer
							- EXTRACT(ISODOW FROM timezone('Africa/Brazzaville', now()))::integer
							+ 7
						) % 7
				)
			)
			ON CONFLICT (class_subject_id, sort_order) DO UPDATE
			SET title = EXCLUDED.title,
			    first_page = EXCLUDED.first_page,
			    last_page = EXCLUDED.last_page,
			    page_label = EXCLUDED.page_label,
			    note = EXCLUDED.note,
			    weekday = EXCLUDED.weekday,
			    scheduled_on = CASE
			        WHEN EXCLUDED.weekday IS NULL THEN NULL
			        WHEN $9::date IS NULL
			             AND syllabus_chapters.weekday IS NOT DISTINCT FROM EXCLUDED.weekday
			        THEN syllabus_chapters.scheduled_on
			        ELSE EXCLUDED.scheduled_on
			    END
			RETURNING id
		`,
			subjectUUID,
			chapter.Title,
			nullablePage(chapter.FirstPage),
			nullablePage(chapter.LastPage),
			chapter.Page,
			chapter.Note,
			sortOrder,
			nullableWeekday(chapter.Weekday),
			nullableScheduleDate(chapter.ScheduledOn),
		).Scan(&chapterUUID)
		if err != nil {
			return fmt.Errorf("enregistrer un chapitre du syllabus: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM syllabus_parts WHERE chapter_id = $1`,
			chapterUUID,
		); err != nil {
			return fmt.Errorf("remplacer les sous-titres du chapitre: %w", err)
		}
		completedSubtitles := make(map[string]struct{}, len(chapter.CompletedSubtitles))
		for _, subtitle := range chapter.CompletedSubtitles {
			completedSubtitles[subtitle] = struct{}{}
		}
		for partOrder, subtitle := range chapter.Subtitles {
			_, completed := completedSubtitles[subtitle]
			var completedOn any
			if completed {
				if date, exists := chapter.CompletedSubtitlesOn[subtitle]; exists {
					completedOn = date
				}
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO syllabus_parts (
					chapter_id, title, sort_order, is_completed, completed_on
				)
				VALUES ($1, $2, $3, $4, $5)
			`, chapterUUID, subtitle, partOrder, completed, completedOn); err != nil {
				return fmt.Errorf("enregistrer un sous-titre du chapitre: %w", err)
			}
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM syllabus_chapter_documents WHERE chapter_id = $1`,
			chapterUUID,
		); err != nil {
			return fmt.Errorf("remplacer les ressources du chapitre: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM syllabus_chapter_courses WHERE chapter_id = $1`,
			chapterUUID,
		); err != nil {
			return fmt.Errorf("remplacer les cours du chapitre: %w", err)
		}
		for attachmentOrder, documentID := range chapter.AttachmentIDs {
			documentUUID, err := uuidValue(documentID)
			if err != nil {
				return application.ErrInvalidTeacherSyllabus
			}
			result, err := tx.Exec(ctx, `
				INSERT INTO syllabus_chapter_documents (chapter_id, document_id, sort_order)
				SELECT $1, sac_documents.id, $3
				FROM sac_documents
				WHERE sac_documents.id = $2
				  AND sac_documents.owner_user_id = $4
			`, chapterUUID, documentUUID, attachmentOrder, teacherUUID)
			if err != nil {
				return fmt.Errorf("attacher une ressource au chapitre: %w", err)
			}
			if result.RowsAffected() == 0 {
				return application.ErrInvalidTeacherSyllabus
			}
		}
		for courseOrder, courseID := range chapter.CourseIDs {
			courseUUID, err := uuidValue(courseID)
			if err != nil {
				return application.ErrInvalidTeacherSyllabus
			}
			result, err := tx.Exec(ctx, `
				INSERT INTO syllabus_chapter_courses (chapter_id, course_id, sort_order)
				SELECT $1, courses.id, $3
				FROM courses
				JOIN syllabus_chapters ON syllabus_chapters.id = $1
				JOIN class_subjects
				  ON class_subjects.id = syllabus_chapters.class_subject_id
				 AND class_subjects.class_id = courses.class_id
				WHERE syllabus_chapters.id = $1
				  AND courses.id = $2
				  AND courses.created_by = $4
			`, chapterUUID, courseUUID, courseOrder, teacherUUID)
			if err != nil {
				return fmt.Errorf("attacher un cours au chapitre: %w", err)
			}
			if result.RowsAffected() == 0 {
				return application.ErrInvalidTeacherSyllabus
			}
		}
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM syllabus_chapters
		WHERE class_subject_id = $1
		  AND sort_order >= $2
	`, subjectUUID, len(input.Chapters)); err != nil {
		return fmt.Errorf("supprimer les chapitres retirés du syllabus: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider le syllabus: %w", err)
	}
	return nil
}

func nullablePage(page *int32) any {
	if page == nil {
		return nil
	}
	return *page
}

func nullableWeekday(weekday *int16) any {
	if weekday == nil {
		return nil
	}
	return *weekday
}

func nullableScheduleDate(scheduledOn *time.Time) any {
	if scheduledOn == nil {
		return nil
	}
	return pgtype.Date{Time: *scheduledOn, Valid: true}
}
