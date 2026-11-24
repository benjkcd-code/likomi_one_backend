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

type joinCodeRegenerator interface {
	Execute(context.Context, application.Principal, string) (application.JoinCodeResult, error)
}

// NewTeacherClassJoinCodeHandler régénère le code de rattachement d'une classe.
func NewTeacherClassJoinCodeHandler(
	service joinCodeRegenerator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le générateur de code de classe est requis")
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
		result, err := service.Execute(r.Context(), principal, chi.URLParam(r, "classId"))
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
			return
		case err != nil:
			logger.Error("régénération du code de classe impossible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "join_code_unavailable")
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, map[string]string{
			"join_code":  result.JoinCode,
			"expires_at": result.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}, nil
}
