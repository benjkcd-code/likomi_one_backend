package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

// ReadTeacherClassDetail lit la classe, ses matières, son programme et ses
// séances. Une classe qui n'appartient pas au professeur est introuvable.
func (r *Repository) ReadTeacherClassDetail(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
) (application.ClassDetailRecord, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.ClassDetailRecord{}, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return application.ClassDetailRecord{}, application.ErrTeacherCourseNotFound
	}

	row, err := r.queries.GetTeacherClassDetail(ctx, genere.GetTeacherClassDetailParams{
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ClassDetailRecord{}, application.ErrTeacherCourseNotFound
	}
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire le détail de la classe: %w", err)
	}

	record := application.ClassDetailRecord{
		Name:         row.Name,
		Level:        row.Level,
		SchoolName:   row.SchoolName,
		StudentCount: int(row.StudentCount),
		MaleCount:    int(row.MaleCount),
		FemaleCount:  int(row.FemaleCount),
		Subjects:     []application.SubjectRecord{},
		Chapters:     []application.ChapterRecord{},
		Lessons:      []application.LessonRecord{},
	}
	if row.AnnualHours.Valid {
		hours := int(row.AnnualHours.Int32)
		record.AnnualHours = &hours
	}
	if row.JoinCode.Valid && row.JoinCode.String != "" {
		code := row.JoinCode.String
		record.JoinCode = &code
	}
	record.ID, err = uuidString(row.ID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
	}

	subjects, err := r.queries.ListClassSubjects(ctx, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les matières de la classe: %w", err)
	}
	for _, matiere := range subjects {
		id, err := uuidString(matiere.ID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir l'identifiant de la matière: %w", err)
		}
		var annualHours *int
		if matiere.AnnualHours.Valid {
			hours := int(matiere.AnnualHours.Int32)
			annualHours = &hours
		}
		record.Subjects = append(record.Subjects, application.SubjectRecord{
			ID:                 id,
			Name:               matiere.Name,
			TeacherName:        matiere.TeacherName,
			AnnualHours:        annualHours,
			ScheduleConfigured: matiere.ScheduleConfigured,
		})
	}
	noteRows, err := r.pool.Query(ctx, `
		SELECT class_subject_notes.class_subject_id::text, class_subject_notes.content
		FROM class_subject_notes
		JOIN class_subjects
		  ON class_subjects.id = class_subject_notes.class_subject_id
		WHERE class_subjects.class_id = $1
	`, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les notes des matières de la classe: %w", err)
	}
	defer noteRows.Close()
	notesBySubject := make(map[string]string)
	for noteRows.Next() {
		var subjectID, note string
		if err := noteRows.Scan(&subjectID, &note); err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("lire une note de matière: %w", err)
		}
		notesBySubject[subjectID] = note
	}
	if err := noteRows.Err(); err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("parcourir les notes des matières: %w", err)
	}
	for index := range record.Subjects {
		record.Subjects[index].Note = notesBySubject[record.Subjects[index].ID]
	}

	chapters, err := r.queries.ListClassSyllabusChapters(ctx, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire le programme de la classe: %w", err)
	}
	for _, chapitre := range chapters {
		id, err := uuidString(chapitre.ID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir l'identifiant du chapitre: %w", err)
		}
		subjectID, err := uuidString(chapitre.ClassSubjectID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir la matière du chapitre: %w", err)
		}
		record.Chapters = append(record.Chapters, application.ChapterRecord{
			ID:                   id,
			ClassSubjectID:       subjectID,
			Title:                chapitre.Title,
			FirstPage:            pageOptionnelle(chapitre.FirstPage),
			LastPage:             pageOptionnelle(chapitre.LastPage),
			Page:                 chapitre.PageLabel,
			Note:                 chapitre.Note,
			CompletedSubtitlesOn: map[string]time.Time{},
			Weekday:              weekdayOptionnel(chapitre.Weekday),
			ScheduledOn:          dateOptionnelle(chapitre.ScheduledOn),
		})
	}

	chapterIndexes := make(map[string]int, len(record.Chapters))
	for index, chapitre := range record.Chapters {
		chapterIndexes[chapitre.ID] = index
	}
	parts, err := r.queries.ListClassSyllabusParts(ctx, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les sous-titres des chapitres: %w", err)
	}
	for _, part := range parts {
		chapterID, err := uuidString(part.ChapterID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir le chapitre du sous-titre: %w", err)
		}
		if index, ok := chapterIndexes[chapterID]; ok {
			record.Chapters[index].Subtitles = append(
				record.Chapters[index].Subtitles,
				part.Title,
			)
			if part.IsCompleted {
				record.Chapters[index].CompletedSubtitles = append(
					record.Chapters[index].CompletedSubtitles,
					part.Title,
				)
			}
			if part.CompletedOn.Valid {
				record.Chapters[index].CompletedSubtitlesOn[part.Title] = part.CompletedOn.Time
			}
		}
	}

	attachments, err := r.queries.ListClassSyllabusChapterDocuments(ctx, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les ressources des chapitres: %w", err)
	}
	for _, attachment := range attachments {
		chapterID, err := uuidString(attachment.ChapterID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir le chapitre de la ressource: %w", err)
		}
		documentID, err := uuidString(attachment.DocumentID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir l'identifiant de la ressource: %w", err)
		}
		record.ChapterAttachments = append(record.ChapterAttachments, application.ChapterAttachmentRecord{
			ChapterID:  chapterID,
			DocumentID: documentID,
			Title:      attachment.Title,
			Kind:       attachment.Kind,
		})
	}
	courseRows, err := r.pool.Query(ctx, `
		SELECT syllabus_chapter_courses.chapter_id::text,
		       courses.id::text,
		       courses.title
		FROM syllabus_chapter_courses
		JOIN syllabus_chapters
		  ON syllabus_chapters.id = syllabus_chapter_courses.chapter_id
		JOIN class_subjects
		  ON class_subjects.id = syllabus_chapters.class_subject_id
		JOIN courses ON courses.id = syllabus_chapter_courses.course_id
		WHERE class_subjects.class_id = $1
		ORDER BY syllabus_chapter_courses.chapter_id,
		         syllabus_chapter_courses.sort_order
	`, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les cours des chapitres: %w", err)
	}
	for courseRows.Next() {
		var chapterID, courseID, title string
		if err := courseRows.Scan(&chapterID, &courseID, &title); err != nil {
			courseRows.Close()
			return application.ClassDetailRecord{}, fmt.Errorf("lire un cours de chapitre: %w", err)
		}
		record.ChapterCourses = append(record.ChapterCourses, application.ChapterCourseRecord{
			ChapterID: chapterID,
			CourseID:  courseID,
			Title:     title,
		})
	}
	if err := courseRows.Err(); err != nil {
		courseRows.Close()
		return application.ClassDetailRecord{}, fmt.Errorf("parcourir les cours des chapitres: %w", err)
	}
	courseRows.Close()

	scheduleSlots, err := r.queries.ListClassSubjectScheduleSlots(ctx, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les emplois du temps récurrents: %w", err)
	}
	for _, creneau := range scheduleSlots {
		subjectID, err := uuidString(creneau.ClassSubjectID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir la matière du créneau: %w", err)
		}
		record.ScheduleSlots = append(record.ScheduleSlots, application.ScheduleSlotRecord{
			ClassSubjectID: subjectID,
			Weekday:        creneau.Weekday,
			Time:           creneau.TimeLabel,
			Room:           creneau.Room,
		})
	}

	lessons, err := r.queries.ListClassLessonsDetail(ctx, classUUID)
	if err != nil {
		return application.ClassDetailRecord{}, fmt.Errorf("lire les séances de la classe: %w", err)
	}
	for _, seance := range lessons {
		id, err := uuidString(seance.ID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir l'identifiant de la séance: %w", err)
		}
		subjectID, err := uuidString(seance.ClassSubjectID)
		if err != nil {
			return application.ClassDetailRecord{}, fmt.Errorf("convertir la matière de la séance: %w", err)
		}
		record.Lessons = append(record.Lessons, application.LessonRecord{
			ID:             id,
			ClassSubjectID: subjectID,
			Title:          seance.Title,
			StartsAt:       seance.StartsAt.Time,
			EndsAt:         seance.EndsAt.Time,
			Room:           seance.Room,
			ChapterTitle:   seance.ChapterTitle,
			Status:         seance.LessonStatus,
		})
	}
	return record, nil
}

func weekdayOptionnel(valeur pgtype.Int2) *int16 {
	if !valeur.Valid {
		return nil
	}
	weekday := valeur.Int16
	return &weekday
}

func dateOptionnelle(valeur pgtype.Date) *time.Time {
	if !valeur.Valid {
		return nil
	}
	date := valeur.Time
	return &date
}

func pageOptionnelle(valeur pgtype.Int4) *int {
	if !valeur.Valid {
		return nil
	}
	page := int(valeur.Int32)
	return &page
}

// RegenerateClassJoinCode remplace le code d'une classe du professeur.
func (r *Repository) RegenerateClassJoinCode(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, joinCode, joinCodeHash string,
	expiresAt time.Time,
) (string, time.Time, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return "", time.Time{}, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return "", time.Time{}, application.ErrTeacherCourseNotFound
	}
	row, err := r.queries.RegenerateTeacherClassJoinCode(
		ctx,
		genere.RegenerateTeacherClassJoinCodeParams{
			JoinCode:          pgtype.Text{String: joinCode, Valid: joinCode != ""},
			JoinCodeHash:      joinCodeHash,
			JoinCodeExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
			ClassID:           classUUID,
			TeacherUserID:     teacherUUID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, application.ErrTeacherCourseNotFound
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("régénérer le code de la classe: %w", err)
	}
	if !row.JoinCode.Valid {
		return "", time.Time{}, errors.New("le code régénéré n'a pas été enregistré")
	}
	return row.JoinCode.String, row.JoinCodeExpiresAt.Time, nil
}
