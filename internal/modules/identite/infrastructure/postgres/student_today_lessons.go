package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *Repository) ReadStudentTodayLessons(
	ctx context.Context,
	studentID domaine.UserID,
	day time.Time,
) (application.StudentTodayLessonsData, error) {
	data := application.StudentTodayLessonsData{
		Lessons:       []application.StudentTodayLesson{},
		SyllabusItems: []application.StudentTodaySyllabusItem{},
	}
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.StudentTodayLessonsData{}, err
	}
	rows, err := r.queries.ListStudentDashboardLessons(
		ctx,
		genere.ListStudentDashboardLessonsParams{
			StudentUserID: studentUUID,
			Day:           pgtype.Date{Time: day, Valid: true},
		},
	)
	if err != nil {
		return application.StudentTodayLessonsData{}, fmt.Errorf("lire les cours du jour de l'élève: %w", err)
	}
	data.Lessons = make([]application.StudentTodayLesson, 0, len(rows))
	for _, row := range rows {
		lessonID, err := uuidString(row.ID)
		if err != nil {
			return application.StudentTodayLessonsData{}, fmt.Errorf("convertir l'identifiant du cours élève: %w", err)
		}
		data.Lessons = append(data.Lessons, application.StudentTodayLesson{
			ID:          lessonID,
			Title:       row.Title,
			StartsAt:    row.StartsAt.Time,
			EndsAt:      row.EndsAt.Time,
			Room:        row.Room,
			ClassName:   row.ClassName,
			SubjectName: row.SubjectName,
			SchoolName:  row.SchoolName,
			Status:      row.LessonStatus,
		})
	}

	recurringRows, err := r.pool.Query(ctx, `
		WITH student_classes AS (
			SELECT class_memberships.class_id
			FROM class_memberships
			JOIN classes ON classes.id = class_memberships.class_id
			WHERE class_memberships.student_user_id = $1
			  AND class_memberships.status = 'active'
			  AND classes.closed_at IS NULL
		)
		SELECT
			classes.name,
			class_subjects.name,
			COALESCE(schools.name, ''),
			class_subject_schedule_slots.time_label,
			class_subject_schedule_slots.room,
			COALESCE(today_chapters.title, class_subjects.name)
		FROM student_classes
		JOIN classes ON classes.id = student_classes.class_id
		JOIN class_subjects ON class_subjects.class_id = classes.id
		JOIN class_subject_schedule_slots
		  ON class_subject_schedule_slots.class_subject_id = class_subjects.id
		 AND class_subject_schedule_slots.weekday = $2
		LEFT JOIN LATERAL (
			SELECT syllabus_chapters.title
			FROM syllabus_chapters
			WHERE syllabus_chapters.class_subject_id = class_subjects.id
			  AND syllabus_chapters.weekday = class_subject_schedule_slots.weekday
			  AND (
				syllabus_chapters.scheduled_on IS NULL
				OR syllabus_chapters.scheduled_on = $3::date
			  )
			ORDER BY syllabus_chapters.sort_order
		) AS today_chapters ON true
		LEFT JOIN schools ON schools.id = classes.school_id
		ORDER BY classes.id, class_subjects.id, today_chapters.title
	`, studentUUID, dashboardWeekday(day), pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return application.StudentTodayLessonsData{}, fmt.Errorf("lire les créneaux récurrents de l'élève: %w", err)
	}
	defer recurringRows.Close()
	for recurringRows.Next() {
		var className, subjectName, schoolName, timeLabel, room, title string
		if err := recurringRows.Scan(
			&className,
			&subjectName,
			&schoolName,
			&timeLabel,
			&room,
			&title,
		); err != nil {
			return application.StudentTodayLessonsData{}, fmt.Errorf("lire un créneau récurrent de l'élève: %w", err)
		}
		startsAt, endsAt, ok := dashboardRecurringTimes(timeLabel, day)
		if !ok {
			continue
		}
		alreadyDisplayed := false
		for _, lesson := range data.Lessons {
			if lesson.ClassName == className &&
				lesson.SubjectName == subjectName &&
				lesson.Room == room &&
				lesson.Title == title &&
				lesson.StartsAt.Equal(startsAt) &&
				lesson.EndsAt.Equal(endsAt) {
				alreadyDisplayed = true
				break
			}
		}
		if alreadyDisplayed {
			continue
		}
		data.Lessons = append(data.Lessons, application.StudentTodayLesson{
			Title:       title,
			StartsAt:    startsAt,
			EndsAt:      endsAt,
			Room:        room,
			ClassName:   className,
			SubjectName: subjectName,
			SchoolName:  schoolName,
			Status:      "planned",
		})
	}
	if err := recurringRows.Err(); err != nil {
		return application.StudentTodayLessonsData{}, fmt.Errorf("parcourir les créneaux récurrents de l'élève: %w", err)
	}

	for i := 1; i < len(data.Lessons); i++ {
		for j := i; j > 0 && data.Lessons[j].StartsAt.Before(data.Lessons[j-1].StartsAt); j-- {
			data.Lessons[j], data.Lessons[j-1] = data.Lessons[j-1], data.Lessons[j]
		}
	}

	syllabusRows, err := r.pool.Query(ctx, `
		WITH student_classes AS (
			SELECT class_memberships.class_id
			FROM class_memberships
			JOIN classes ON classes.id = class_memberships.class_id
			WHERE class_memberships.student_user_id = $1
			  AND class_memberships.status = 'active'
			  AND classes.closed_at IS NULL
		)
		SELECT
			syllabus_chapters.id,
			classes.name,
			class_subjects.name,
			COALESCE(schools.name, ''),
			syllabus_chapters.title,
			syllabus_chapters.sort_order + 1,
			COALESCE(syllabus_chapters.scheduled_on, $2::date),
			(syllabus_chapters.scheduled_on < $2::date) AS overdue,
			syllabus_parts.title,
			syllabus_parts.is_completed,
			syllabus_parts.completed_on
		FROM student_classes
		JOIN classes ON classes.id = student_classes.class_id
		JOIN class_subjects ON class_subjects.class_id = classes.id
		JOIN syllabus_chapters ON syllabus_chapters.class_subject_id = class_subjects.id
		LEFT JOIN syllabus_parts
		  ON syllabus_parts.chapter_id = syllabus_chapters.id
		 AND (
			syllabus_chapters.scheduled_on IS NULL
			OR syllabus_chapters.scheduled_on >= $2::date
			OR NOT syllabus_parts.is_completed
		 )
		LEFT JOIN schools ON schools.id = classes.school_id
		WHERE (
			syllabus_chapters.scheduled_on = $2::date
			OR (
				syllabus_chapters.scheduled_on IS NULL
				AND syllabus_chapters.weekday = $3
			)
			OR (
				syllabus_chapters.scheduled_on < $2::date
				AND EXISTS (
					SELECT 1
					FROM syllabus_parts AS incomplete_parts
					WHERE incomplete_parts.chapter_id = syllabus_chapters.id
					  AND NOT incomplete_parts.is_completed
				)
			)
		)
		ORDER BY overdue, scheduled_on DESC, classes.id,
		         class_subjects.id, syllabus_chapters.sort_order,
		         syllabus_parts.sort_order
	`, studentUUID, pgtype.Date{Time: day, Valid: true}, dashboardWeekday(day))
	if err != nil {
		return application.StudentTodayLessonsData{}, fmt.Errorf("lire les chapitres du jour de l'élève: %w", err)
	}
	defer syllabusRows.Close()
	itemIndexes := make(map[string]int)
	for syllabusRows.Next() {
		var chapterID pgtype.UUID
		var className, subjectName, schoolName, chapterTitle string
		var chapterNumber int32
		var scheduledOn time.Time
		var overdue bool
		var subtitle pgtype.Text
		var completed pgtype.Bool
		var completedOn pgtype.Date
		if err := syllabusRows.Scan(
			&chapterID,
			&className,
			&subjectName,
			&schoolName,
			&chapterTitle,
			&chapterNumber,
			&scheduledOn,
			&overdue,
			&subtitle,
			&completed,
			&completedOn,
		); err != nil {
			return application.StudentTodayLessonsData{}, fmt.Errorf("lire un chapitre du tableau de bord élève: %w", err)
		}
		id, err := uuidString(chapterID)
		if err != nil {
			return application.StudentTodayLessonsData{}, fmt.Errorf("convertir l'identifiant de chapitre élève: %w", err)
		}
		index, exists := itemIndexes[id]
		if !exists {
			index = len(data.SyllabusItems)
			itemIndexes[id] = index
			data.SyllabusItems = append(data.SyllabusItems, application.StudentTodaySyllabusItem{
				ID:                   id,
				ChapterNumber:        chapterNumber,
				ChapterTitle:         chapterTitle,
				Subtitles:            []string{},
				CompletedSubtitles:   []string{},
				CompletedSubtitlesOn: map[string]time.Time{},
				ClassName:            className,
				SubjectName:          subjectName,
				SchoolName:           schoolName,
				ScheduledOn:          scheduledOn,
				Overdue:              overdue,
			})
		}
		if subtitle.Valid {
			item := &data.SyllabusItems[index]
			item.Subtitles = append(item.Subtitles, subtitle.String)
			if completed.Valid && completed.Bool {
				item.CompletedSubtitles = append(item.CompletedSubtitles, subtitle.String)
				if completedOn.Valid {
					item.CompletedSubtitlesOn[subtitle.String] = completedOn.Time
				}
			}
		}
	}
	if err := syllabusRows.Err(); err != nil {
		return application.StudentTodayLessonsData{}, fmt.Errorf("parcourir les chapitres du tableau de bord élève: %w", err)
	}
	return data, nil
}
