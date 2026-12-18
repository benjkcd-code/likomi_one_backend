package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

func (r *Repository) ReadStudentNotebook(
	ctx context.Context,
	studentID domaine.UserID,
) (application.StudentNotebook, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.StudentNotebook{}, err
	}
	rows, err := r.queries.ReadStudentNotebook(ctx, studentUUID)
	if err != nil {
		return application.StudentNotebook{}, fmt.Errorf("lire le cahier de l'élève: %w", err)
	}
	documentRows, err := r.queries.ListStudentChapterDocuments(ctx, studentUUID)
	if err != nil {
		return application.StudentNotebook{}, fmt.Errorf("lire les documents des chapitres: %w", err)
	}
	notebook := application.StudentNotebook{
		Access:   application.StudentNotebookAccessFull,
		Classes:  []application.StudentNotebookClass{},
		Subjects: []application.StudentNotebookSubject{},
	}
	if len(rows) == 0 {
		return application.StudentNotebook{}, fmt.Errorf("profil élève introuvable")
	}

	notebook.Profile = application.StudentNotebookProfile{
		FirstName: rows[0].FirstName,
		LastName:  rows[0].LastName,
		Phone:     rows[0].Phone,
		Email:     rows[0].Email,
		BirthDate: rows[0].BirthDate,
	}
	classIndexes := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		classID, err := optionalUUIDString(row.ClassID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir l'identifiant de la classe du cahier: %w",
				err,
			)
		}
		if classID == "" {
			continue
		}
		if _, exists := classIndexes[classID]; exists {
			continue
		}
		classIndexes[classID] = struct{}{}
		class := application.StudentNotebookClass{
			ID:         classID,
			Name:       row.ClassName,
			Level:      row.ClassLevel,
			SchoolName: row.SchoolName,
		}
		switch row.MembershipStatus {
		case "active":
			class.Access = application.StudentNotebookAccessFull
		case "pending":
			class.Access = application.StudentNotebookAccessAwaitingTeacher
		default:
			return application.StudentNotebook{}, fmt.Errorf(
				"statut de rattachement inconnu dans le cahier élève: %q",
				row.MembershipStatus,
			)
		}
		notebook.Classes = append(notebook.Classes, class)
	}
	if len(rows) > 0 {
		notebook.ClassName = rows[0].ClassName
		notebook.ClassLevel = rows[0].ClassLevel
		notebook.SchoolName = rows[0].SchoolName
	}
	hasActiveClass := false
	for _, class := range notebook.Classes {
		if class.Access == application.StudentNotebookAccessFull {
			hasActiveClass = true
			break
		}
	}
	if !hasActiveClass && rows[0].HasPendingMembership {
		notebook.Access = application.StudentNotebookAccessAwaitingTeacher
	}
	subjectIndexes := make(map[string]int, len(rows))
	chapterIndexes := make(map[string]map[string]int, len(rows))
	courseIndexes := make(map[string]map[string]map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.Subject == "" {
			continue
		}
		classID, err := optionalUUIDString(row.ClassID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir l'identifiant de la classe du cahier: %w",
				err,
			)
		}
		subjectID, err := optionalUUIDString(row.SubjectID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir l'identifiant de la matière du cahier: %w",
				err,
			)
		}
		subjectIndex, exists := subjectIndexes[subjectID]
		if !exists {
			subjectIndex = len(notebook.Subjects)
			subjectIndexes[subjectID] = subjectIndex
			chapterIndexes[subjectID] = make(map[string]int)
			courseIndexes[subjectID] = make(map[string]map[string]struct{})
			notebook.Subjects = append(notebook.Subjects, application.StudentNotebookSubject{
				ID:        subjectID,
				ClassID:   classID,
				ClassName: row.ClassName,
				Name:      row.Subject,
				Teacher:   row.Teacher,
				Chapters:  []application.StudentNotebookChapter{},
			})
		}

		chapterID, err := optionalUUIDString(row.ChapterID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir l'identifiant du chapitre du cahier: %w",
				err,
			)
		}
		if chapterID == "" {
			continue
		}
		chapterIndex, exists := chapterIndexes[subjectID][chapterID]
		if !exists {
			chapterIndex = len(notebook.Subjects[subjectIndex].Chapters)
			chapterIndexes[subjectID][chapterID] = chapterIndex
			courseIndexes[subjectID][chapterID] = make(map[string]struct{})
			notebook.Subjects[subjectIndex].Chapters = append(
				notebook.Subjects[subjectIndex].Chapters,
				application.StudentNotebookChapter{
					ID:                       chapterID,
					Title:                    row.ChapterTitle,
					Weekday:                  weekdayOptionnel(row.Weekday),
					ScheduledOn:              dateOptionnelle(row.ScheduledOn),
					Subchapters:              []string{},
					CompletedSubchapters:     []string{},
					CompletedSubchapterDates: map[string]time.Time{},
					Courses:                  []application.StudentNotebookCourse{},
					Documents:                []application.StudentNotebookDocument{},
				},
			)
		}
		if row.PartID.Valid && row.PartTitle != "" {
			chapter := &notebook.Subjects[subjectIndex].Chapters[chapterIndex]
			chapter.Subchapters = append(chapter.Subchapters, row.PartTitle)
			if row.PartCompleted.Valid && row.PartCompleted.Bool {
				chapter.CompletedSubchapters = append(
					chapter.CompletedSubchapters,
					row.PartTitle,
				)
				if row.PartCompletedOn.Valid {
					chapter.CompletedSubchapterDates[row.PartTitle] = row.PartCompletedOn.Time
				}
			}
		}
		if row.CourseID != "" {
			if _, exists := courseIndexes[subjectID][chapterID][row.CourseID]; !exists {
				courseIndexes[subjectID][chapterID][row.CourseID] = struct{}{}
				chapter := &notebook.Subjects[subjectIndex].Chapters[chapterIndex]
				chapter.Courses = append(chapter.Courses, application.StudentNotebookCourse{
					ID:      row.CourseID,
					Title:   row.CourseTitle,
					Content: row.CourseContent,
					Summary: row.CourseSummary,
				})
			}
		}
	}
	for _, row := range documentRows {
		subjectID, err := uuidString(row.SubjectID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir la matière du document de chapitre: %w",
				err,
			)
		}
		chapterID, err := uuidString(row.ChapterID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir le chapitre du document: %w",
				err,
			)
		}
		documentID, err := uuidString(row.DocumentID)
		if err != nil {
			return application.StudentNotebook{}, fmt.Errorf(
				"convertir l'identifiant du document de chapitre: %w",
				err,
			)
		}
		subjectIndex, subjectExists := subjectIndexes[subjectID]
		chapterIndex, chapterExists := chapterIndexes[subjectID][chapterID]
		if !subjectExists || !chapterExists {
			return application.StudentNotebook{}, fmt.Errorf(
				"document de chapitre absent du cahier élève: chapitre %s",
				chapterID,
			)
		}
		chapter := &notebook.Subjects[subjectIndex].Chapters[chapterIndex]
		chapter.Documents = append(chapter.Documents, application.StudentNotebookDocument{
			ID:       documentID,
			Title:    row.Title,
			FileName: row.FileName,
			MimeType: row.MimeType,
		})
	}
	return notebook, nil
}
