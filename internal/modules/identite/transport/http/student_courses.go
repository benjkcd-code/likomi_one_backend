package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentCourseLister interface {
	Execute(context.Context, application.Principal) ([]application.StudentCourse, error)
}

type studentCourseBlockResponse struct {
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Attachment string `json:"attachment"`
}

type studentCourseSectionResponse struct {
	Title  string                       `json:"title"`
	Blocks []studentCourseBlockResponse `json:"blocks"`
}

type studentCourseResponse struct {
	ID        string                         `json:"id"`
	ClassID   string                         `json:"class_id"`
	ClassName string                         `json:"class_name"`
	Title     string                         `json:"title"`
	Sections  []studentCourseSectionResponse `json:"sections"`
}

type studentCoursesResponse struct {
	Courses []studentCourseResponse `json:"courses"`
}

// NewStudentCoursesHandler expose les cours publiés des classes actives de l'élève.
func NewStudentCoursesHandler(
	service studentCourseLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des cours élève est requis")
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
		courses, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture des cours élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "courses_unavailable")
			return
		}

		response := studentCoursesResponse{
			Courses: make([]studentCourseResponse, 0, len(courses)),
		}
		for _, course := range courses {
			item := studentCourseResponse{
				ID:        course.ID,
				ClassID:   course.ClassID,
				ClassName: course.ClassName,
				Title:     course.Title,
				Sections:  make([]studentCourseSectionResponse, 0, len(course.Sections)),
			}
			for _, section := range course.Sections {
				part := studentCourseSectionResponse{
					Title:  section.Title,
					Blocks: make([]studentCourseBlockResponse, 0, len(section.Blocks)),
				}
				for _, block := range section.Blocks {
					part.Blocks = append(part.Blocks, studentCourseBlockResponse{
						Kind:       block.Kind,
						Text:       block.Text,
						Attachment: block.Attachment,
					})
				}
				item.Sections = append(item.Sections, part)
			}
			response.Courses = append(response.Courses, item)
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}
