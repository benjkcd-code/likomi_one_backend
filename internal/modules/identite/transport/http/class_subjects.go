package http

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type classSubjectAdder interface {
	Execute(context.Context, application.Principal, string, string) (application.ClassSubjectResult, error)
}

type classJoinerByCode interface {
	Execute(context.Context, application.Principal, string, string) (application.ClassSubjectResult, error)
}

type classSubjectResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Level       string `json:"level"`
	SchoolName  string `json:"school_name"`
	SubjectName string `json:"subject_name"`
	JoinCode    string `json:"join_code"`
}

func classSubjectResponseFrom(result application.ClassSubjectResult) classSubjectResponse {
	return classSubjectResponse{
		ID:          result.ClassID,
		Name:        result.Name,
		Level:       result.Level,
		SchoolName:  result.SchoolName,
		SubjectName: result.SubjectName,
		JoinCode:    result.JoinCode,
	}
}

// NewClassSubjectHandler ajoute une matière à une classe du professeur.
func NewClassSubjectHandler(service classSubjectAdder, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage d'ajout de matière est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		var request struct {
			Subject string `json:"subject"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		result, err := service.Execute(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			request.Subject,
		)
		if !repondreErreurMatiere(w, logger, err, "ajout de matière impossible", "subject_add_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, classSubjectResponseFrom(result))
	}, nil
}

// NewClassJoinByCodeHandler rattache le professeur à une classe via son code.
func NewClassJoinByCodeHandler(service classJoinerByCode, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage d'adhésion par code est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		var request struct {
			Code    string `json:"code"`
			Subject string `json:"subject"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		result, err := service.Execute(
			r.Context(),
			principal,
			strings.TrimSpace(request.Code),
			request.Subject,
		)
		if !repondreErreurMatiere(w, logger, err, "adhésion à une classe impossible", "class_join_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, classSubjectResponseFrom(result))
	}, nil
}

func repondreErreurMatiere(
	w stdhttp.ResponseWriter,
	logger *slog.Logger,
	err error,
	messageJournal, codeEchec string,
) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
	case errors.Is(err, application.ErrInvalidTeacherCourse):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
	case errors.Is(err, application.ErrClassJoinCodeUnknown):
		writeAccountError(w, stdhttp.StatusNotFound, "class_code_unknown")
	case errors.Is(err, application.ErrTeacherCourseNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
	case errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
		writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
	case errors.Is(err, application.ErrClassOutsideSchool):
		writeAccountError(w, stdhttp.StatusForbidden, "class_outside_school")
	case errors.Is(err, application.ErrClassSubjectExists):
		writeAccountError(w, stdhttp.StatusConflict, "subject_exists")
	default:
		logger.Error(messageJournal, "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, codeEchec)
	}
	return false
}
