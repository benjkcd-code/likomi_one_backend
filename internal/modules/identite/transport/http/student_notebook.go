package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentNotebookReader interface {
	Execute(context.Context, application.Principal) (application.StudentNotebook, error)
}

type studentNotebookSubjectResponse struct {
	ID        string                           `json:"id"`
	ClassID   string                           `json:"class_id"`
	ClassName string                           `json:"class_name"`
	Subject   string                           `json:"subject"`
	Teacher   string                           `json:"teacher"`
	Chapters  []studentNotebookChapterResponse `json:"chapters"`
}

type studentNotebookClassResponse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Level      string `json:"level"`
	SchoolName string `json:"school_name"`
	Access     string `json:"access"`
}

type studentNotebookChapterResponse struct {
	ID                       string                            `json:"id"`
	Title                    string                            `json:"title"`
	Weekday                  *int16                            `json:"weekday"`
	ScheduledOn              *string                           `json:"scheduled_on"`
	Subchapters              []string                          `json:"subchapters"`
	CompletedSubchapters     []string                          `json:"completed_subchapters"`
	CompletedSubchapterDates map[string]string                 `json:"completed_subchapter_dates"`
	Courses                  []studentNotebookCourseResponse   `json:"courses"`
	Documents                []studentNotebookDocumentResponse `json:"documents"`
}

type studentNotebookCourseResponse struct {
	ID       string                         `json:"id"`
	Title    string                         `json:"title"`
	Content  string                         `json:"content"`
	Summary  string                         `json:"summary"`
	Sections []studentCourseSectionResponse `json:"sections"`
}

type studentNotebookDocumentResponse struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
}

type studentNotebookResponse struct {
	Today      string                           `json:"today"`
	Profile    studentNotebookProfileResponse   `json:"profile"`
	ClassName  string                           `json:"class_name"`
	ClassLevel string                           `json:"class_level"`
	SchoolName string                           `json:"school_name"`
	Classes    []studentNotebookClassResponse   `json:"classes"`
	Subjects   []studentNotebookSubjectResponse `json:"subjects"`
	Access     string                           `json:"access"`
}

type studentNotebookProfileResponse struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	BirthDate string `json:"birth_date"`
}

func NewStudentNotebookHandler(
	service studentNotebookReader,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur du cahier élève est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		notebook, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture du cahier élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "notebook_unavailable")
			return
		}

		response := studentNotebookResponse{
			Today: studentNotebookToday(),
			Profile: studentNotebookProfileResponse{
				FirstName: notebook.Profile.FirstName,
				LastName:  notebook.Profile.LastName,
				Phone:     notebook.Profile.Phone,
				Email:     notebook.Profile.Email,
				BirthDate: notebook.Profile.BirthDate,
			},
			ClassName:  notebook.ClassName,
			ClassLevel: notebook.ClassLevel,
			SchoolName: notebook.SchoolName,
			Access:     notebook.Access,
			Classes:    make([]studentNotebookClassResponse, 0, len(notebook.Classes)),
			Subjects:   make([]studentNotebookSubjectResponse, 0, len(notebook.Subjects)),
		}
		for _, class := range notebook.Classes {
			response.Classes = append(response.Classes, studentNotebookClassResponse{
				ID:         class.ID,
				Name:       class.Name,
				Level:      class.Level,
				SchoolName: class.SchoolName,
				Access:     class.Access,
			})
		}
		for _, subject := range notebook.Subjects {
			chapters := make([]studentNotebookChapterResponse, 0, len(subject.Chapters))
			for _, chapter := range subject.Chapters {
				subchapters := make([]string, 0, len(chapter.Subchapters))
				subchapters = append(subchapters, chapter.Subchapters...)
				completedSubchapters := make([]string, 0, len(chapter.CompletedSubchapters))
				completedSubchapters = append(completedSubchapters, chapter.CompletedSubchapters...)
				completedSubchapterDates := make(map[string]string, len(chapter.CompletedSubchapterDates))
				for subtitle, date := range chapter.CompletedSubchapterDates {
					completedSubchapterDates[subtitle] = date.Format("2006-01-02")
				}
				var scheduledOn *string
				if chapter.ScheduledOn != nil {
					formatted := chapter.ScheduledOn.Format("2006-01-02")
					scheduledOn = &formatted
				}
				chapters = append(chapters, studentNotebookChapterResponse{
					ID:                       chapter.ID,
					Title:                    chapter.Title,
					Weekday:                  chapter.Weekday,
					ScheduledOn:              scheduledOn,
					Subchapters:              subchapters,
					CompletedSubchapters:     completedSubchapters,
					CompletedSubchapterDates: completedSubchapterDates,
					Courses:                  studentNotebookCoursesResponse(chapter.Courses),
					Documents:                studentNotebookDocumentsResponse(chapter.Documents),
				})
			}
			response.Subjects = append(response.Subjects, studentNotebookSubjectResponse{
				ID:        subject.ID,
				ClassID:   subject.ClassID,
				ClassName: subject.ClassName,
				Subject:   subject.Name,
				Teacher:   subject.Teacher,
				Chapters:  chapters,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

func studentNotebookCoursesResponse(
	courses []application.StudentNotebookCourse,
) []studentNotebookCourseResponse {
	result := make([]studentNotebookCourseResponse, 0, len(courses))
	for _, course := range courses {
		item := studentNotebookCourseResponse{
			ID:      course.ID,
			Title:   course.Title,
			Content: course.Content,
			Summary: course.Summary,
			Sections: make(
				[]studentCourseSectionResponse,
				0,
				len(course.Sections),
			),
		}
		for _, section := range course.Sections {
			sectionResponse := studentCourseSectionResponse{
				Title:  section.Title,
				Blocks: make([]studentCourseBlockResponse, 0, len(section.Blocks)),
			}
			for _, block := range section.Blocks {
				sectionResponse.Blocks = append(
					sectionResponse.Blocks,
					studentCourseBlockResponse{
						Kind:       block.Kind,
						Text:       block.Text,
						Attachment: block.Attachment,
					},
				)
			}
			item.Sections = append(item.Sections, sectionResponse)
		}
		result = append(result, item)
	}
	return result
}

func studentNotebookDocumentsResponse(
	documents []application.StudentNotebookDocument,
) []studentNotebookDocumentResponse {
	result := make([]studentNotebookDocumentResponse, 0, len(documents))
	for _, document := range documents {
		result = append(result, studentNotebookDocumentResponse{
			ID:       document.ID,
			Title:    document.Title,
			FileName: document.FileName,
			MimeType: document.MimeType,
		})
	}
	return result
}

type studentChapterDocumentLinker interface {
	StudentChapterDocumentLink(
		context.Context,
		application.Principal,
		string,
		string,
	) (string, time.Time, error)
}

func NewStudentChapterDocumentLinkHandler(
	service studentChapterDocumentLinker,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service de documents de chapitre élève est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		link, _, err := service.StudentChapterDocumentLink(
			r.Context(),
			principal,
			chi.URLParam(r, "chapterId"),
			chi.URLParam(r, "documentId"),
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case errors.Is(err, application.ErrSacDocumentNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "document_not_found")
			return
		case errors.Is(err, application.ErrSacStorageUnavailable):
			writeAccountError(w, stdhttp.StatusServiceUnavailable, "storage_unavailable")
			return
		case err != nil:
			logger.Error("lien du document de chapitre élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "document_unavailable")
			return
		case strings.TrimSpace(link) == "":
			logger.Error("lien du document de chapitre élève vide")
			writeAccountError(w, stdhttp.StatusInternalServerError, "document_unavailable")
			return
		}
		stdhttp.Redirect(w, r, link, stdhttp.StatusTemporaryRedirect)
	}, nil
}

func studentNotebookToday() string {
	now := time.Now().In(time.FixedZone("Africa/Brazzaville", 3600))
	weekdays := [...]string{"Lun.", "Mar.", "Mer.", "Jeu.", "Ven.", "Sam.", "Dim."}
	months := [...]string{
		"jan.", "févr.", "mars", "avr.", "mai", "juin",
		"juil.", "août", "sept.", "oct.", "nov.", "déc.",
	}
	return weekdays[(int(now.Weekday())+6)%len(weekdays)] + " " +
		strconv.Itoa(now.Day()) + " " + months[int(now.Month())-1]
}
