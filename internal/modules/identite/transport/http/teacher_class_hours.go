package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassAnnualHoursWriter interface {
	Execute(context.Context, application.Principal, string, int) error
}

type teacherClassAnnualHoursRequest struct {
	AnnualHours *int `json:"annual_hours"`
}

func NewTeacherClassAnnualHoursHandler(
	service teacherClassAnnualHoursWriter,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur du volume horaire de classe est requis")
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
		var input teacherClassAnnualHoursRequest
		if !decodeTeacherCourseBody(w, r, &input) {
			return
		}
		if input.AnnualHours == nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		err := service.Execute(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			*input.AnnualHours,
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
		case errors.Is(err, application.ErrInvalidTeacherClassHours):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_annual_hours")
		case err != nil:
			logger.Error("enregistrement des heures annuelles indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "class_unavailable")
		default:
			w.WriteHeader(stdhttp.StatusNoContent)
		}
	}, nil
}
