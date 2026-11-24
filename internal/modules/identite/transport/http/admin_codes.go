package http

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type adminSchoolLister interface {
	Execute(context.Context) ([]application.AdminSchool, error)
}

type adminTeacherLister interface {
	Execute(context.Context) ([]application.AdminTeacher, error)
}

type adminRegistrationCodeGenerator interface {
	Execute(context.Context, string, int) (application.AdminGeneratedCode, error)
}

type adminLoginCodeGenerator interface {
	Execute(context.Context, string, string, int) (application.AdminGeneratedCode, error)
}

type adminSchoolResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type adminSchoolsResponse struct {
	Schools []adminSchoolResponse `json:"schools"`
}

type adminTeacherResponse struct {
	ID        string     `json:"id"`
	FirstName string     `json:"first_name"`
	LastName  string     `json:"last_name"`
	Phone     string     `json:"phone"`
	Email     string     `json:"email"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
}

type adminTeachersResponse struct {
	Teachers []adminTeacherResponse `json:"teachers"`
}

type adminCodeResponse struct {
	Code      string                `json:"code"`
	ExpiresAt time.Time             `json:"expires_at"`
	School    *adminSchoolResponse  `json:"school,omitempty"`
	Teacher   *adminTeacherResponse `json:"teacher,omitempty"`
}

type adminRegistrationCodeRequest struct {
	SchoolID     string `json:"school_id"`
	ValidForDays int    `json:"valid_for_days"`
}

type adminLoginCodeRequest struct {
	Contact      string `json:"contact"`
	UserID       string `json:"user_id"`
	ValidForDays int    `json:"valid_for_days"`
}

// NewAdminSchoolsHandler liste les établissements pour l'interface admin.
func NewAdminSchoolsHandler(service adminSchoolLister, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des établissements admin est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		schools, err := service.Execute(r.Context())
		if err != nil {
			logger.Error("lecture des établissements admin indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "admin_unavailable")
			return
		}
		response := adminSchoolsResponse{
			Schools: make([]adminSchoolResponse, 0, len(schools)),
		}
		for _, school := range schools {
			response.Schools = append(response.Schools, adminSchoolResponse{
				ID:   school.ID,
				Name: school.Name,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

// NewAdminTeachersHandler liste les professeurs pour l'interface admin.
func NewAdminTeachersHandler(service adminTeacherLister, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des professeurs admin est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		teachers, err := service.Execute(r.Context())
		if err != nil {
			logger.Error("lecture des professeurs admin indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "admin_unavailable")
			return
		}
		response := adminTeachersResponse{
			Teachers: make([]adminTeacherResponse, 0, len(teachers)),
		}
		for _, teacher := range teachers {
			response.Teachers = append(response.Teachers, adminTeacherResponseFrom(teacher))
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

// NewAdminTeacherRegistrationCodeHandler émet un code d'inscription professeur.
func NewAdminTeacherRegistrationCodeHandler(
	service adminRegistrationCodeGenerator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le générateur de code d'inscription est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if !adminJSONContent(w, r) {
			return
		}
		var request adminRegistrationCodeRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		generated, err := service.Execute(r.Context(), request.SchoolID, request.ValidForDays)
		if !writeAdminCodeResult(w, logger, err, generated, "génération du code d'inscription") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, adminCodeResponseFrom(generated))
	}, nil
}

// NewAdminTeacherLoginCodeHandler émet un code de reconnexion professeur.
func NewAdminTeacherLoginCodeHandler(
	service adminLoginCodeGenerator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le générateur de code de reconnexion est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if !adminJSONContent(w, r) {
			return
		}
		var request adminLoginCodeRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		generated, err := service.Execute(
			r.Context(),
			request.Contact,
			request.UserID,
			request.ValidForDays,
		)
		if !writeAdminCodeResult(w, logger, err, generated, "génération du code de reconnexion") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, adminCodeResponseFrom(generated))
	}, nil
}

func writeAdminCodeResult(
	w stdhttp.ResponseWriter,
	logger *slog.Logger,
	err error,
	generated application.AdminGeneratedCode,
	action string,
) bool {
	switch {
	case errors.Is(err, application.ErrInvalidAdminCodeRequest):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		return false
	case errors.Is(err, application.ErrAdminSchoolNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "school_not_found")
		return false
	case errors.Is(err, application.ErrAdminTeacherNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "teacher_not_found")
		return false
	case errors.Is(err, application.ErrAdminTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusUnprocessableEntity, "teacher_role_required")
		return false
	case err != nil:
		logger.Error(action+" indisponible", "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, "admin_unavailable")
		return false
	}
	return true
}

func adminJSONContent(w stdhttp.ResponseWriter, r *stdhttp.Request) bool {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
		return false
	}
	return true
}

func adminCodeResponseFrom(generated application.AdminGeneratedCode) adminCodeResponse {
	response := adminCodeResponse{
		Code:      generated.Code,
		ExpiresAt: generated.ExpiresAt,
	}
	if generated.School != nil {
		response.School = &adminSchoolResponse{
			ID:   generated.School.ID,
			Name: generated.School.Name,
		}
	}
	if generated.Teacher != nil {
		teacher := adminTeacherResponseFrom(*generated.Teacher)
		response.Teacher = &teacher
	}
	return response
}

func adminTeacherResponseFrom(teacher application.AdminTeacher) adminTeacherResponse {
	response := adminTeacherResponse{
		ID:        teacher.ID,
		FirstName: teacher.FirstName,
		LastName:  teacher.LastName,
		Phone:     teacher.Phone,
		Email:     teacher.Email,
	}
	if !teacher.CreatedAt.IsZero() {
		createdAt := teacher.CreatedAt
		response.CreatedAt = &createdAt
	}
	return response
}
