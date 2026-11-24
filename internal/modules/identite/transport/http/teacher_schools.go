package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherSchoolAdder interface {
	Execute(context.Context, application.Principal, string) (application.TeacherSchool, error)
}

type teacherSchoolLister interface {
	Execute(context.Context, application.Principal) ([]application.TeacherSchool, error)
}

type teacherSchoolResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type teacherSchoolsResponse struct {
	Schools []teacherSchoolResponse `json:"schools"`
}

type addTeacherSchoolRequest struct {
	TeacherCode string `json:"teacher_code"`
}

func NewListTeacherSchoolsHandler(service teacherSchoolLister, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service de lecture des établissements du professeur est requis")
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
		schools, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case err != nil:
			logger.Error("lecture des établissements du professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "teacher_schools_unavailable")
			return
		}

		response := teacherSchoolsResponse{Schools: make([]teacherSchoolResponse, 0, len(schools))}
		for _, school := range schools {
			response.Schools = append(response.Schools, teacherSchoolResponse{
				ID:   school.ID,
				Name: school.Name,
			})
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(stdhttp.StatusOK)
		_ = json.NewEncoder(w).Encode(response)
	}, nil
}

func NewAddTeacherSchoolHandler(service teacherSchoolAdder, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service d'ajout d'établissement au professeur est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		r.Body = stdhttp.MaxBytesReader(w, r.Body, 4096)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var request addTeacherSchoolRequest
		if err := decoder.Decode(&request); err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}

		school, err := service.Execute(r.Context(), principal, request.TeacherCode)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrInvalidTeacherCode):
			writeAccountError(w, stdhttp.StatusUnprocessableEntity, "invalid_teacher_code")
			return
		case errors.Is(err, application.ErrTeacherSchoolAlreadyAssigned):
			writeAccountError(w, stdhttp.StatusConflict, "school_already_assigned")
			return
		case err != nil:
			logger.Error("ajout d'établissement au professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "teacher_school_add_failed")
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(stdhttp.StatusCreated)
		_ = json.NewEncoder(w).Encode(teacherSchoolResponse{ID: school.ID, Name: school.Name})
	}, nil
}
