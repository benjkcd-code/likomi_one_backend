package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strings"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassCreator interface {
	Execute(
		context.Context,
		application.Principal,
		application.TeacherClassInput,
	) (application.CreatedTeacherClass, error)
}

type teacherClassCreationRequest struct {
	SchoolID string `json:"school_id"`
	Name     string `json:"name"`
	Level    string `json:"level"`
	Subject  string `json:"subject"`
}

type teacherClassCreationResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Level    string `json:"level"`
	School   string `json:"school_name"`
	Subject  string `json:"subject_name"`
	JoinCode string `json:"join_code"`
}

func NewTeacherClassCreationHandler(
	service teacherClassCreator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de création de classe professeur est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		r.Body = stdhttp.MaxBytesReader(w, r.Body, 8192)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var request teacherClassCreationRequest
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

		created, err := service.Execute(r.Context(), principal, application.TeacherClassInput{
			SchoolID: strings.TrimSpace(request.SchoolID),
			Name:     request.Name,
			Level:    request.Level,
			Subject:  request.Subject,
		})
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrInvalidTeacherClass):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		case errors.Is(err, application.ErrTeacherSchoolNotAssigned):
			writeAccountError(w, stdhttp.StatusForbidden, "school_not_assigned")
			return
		case err != nil:
			logger.Error("création de classe professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "class_creation_failed")
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(stdhttp.StatusCreated)
		_ = json.NewEncoder(w).Encode(teacherClassCreationResponse{
			ID:       created.ID,
			Name:     created.Name,
			Level:    created.Level,
			School:   created.SchoolName,
			Subject:  created.SubjectName,
			JoinCode: created.JoinCode,
		})
	}, nil
}
