package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type classStudentLister interface {
	Execute(context.Context, application.Principal, string) ([]application.ClassStudent, error)
}

type classStudentResponse struct {
	ID        string  `json:"id"`
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	Gender    string  `json:"gender"`
	BirthDate *string `json:"birth_date"`
	JoinedAt  string  `json:"joined_at"`
}

type classStudentsResponse struct {
	Students []classStudentResponse `json:"students"`
}

// NewClassStudentsHandler liste les élèves acceptés dans une classe.
func NewClassStudentsHandler(
	service classStudentLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des élèves de la classe est requis")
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
		students, err := service.Execute(r.Context(), principal, chi.URLParam(r, "classId"))
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrTeacherCourseNotFound),
			errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
			writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
			return
		case err != nil:
			logger.Error("lecture des élèves de la classe indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "students_unavailable")
			return
		}

		response := classStudentsResponse{
			Students: make([]classStudentResponse, 0, len(students)),
		}
		for _, student := range students {
			var birthDate *string
			if student.BirthDate != nil {
				value := student.BirthDate.UTC().Format("2006-01-02")
				birthDate = &value
			}
			response.Students = append(response.Students, classStudentResponse{
				ID:        student.ID,
				FirstName: student.FirstName,
				LastName:  student.LastName,
				Gender:    student.Gender,
				BirthDate: birthDate,
				JoinedAt:  student.JoinedAt.UTC().Format(time.RFC3339),
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}
