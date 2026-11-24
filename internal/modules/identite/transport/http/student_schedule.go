package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentScheduleLister interface {
	Execute(context.Context, application.Principal) ([]application.StudentScheduleSlot, error)
}

type studentScheduleSlotResponse struct {
	ID        string `json:"id"`
	ClassID   string `json:"class_id"`
	ClassName string `json:"class_name"`
	Subject   string `json:"subject"`
	Teacher   string `json:"teacher"`
	Weekday   int16  `json:"weekday"`
	Time      string `json:"time"`
	Room      string `json:"room"`
}

type studentScheduleResponse struct {
	Slots []studentScheduleSlotResponse `json:"slots"`
}

func NewStudentScheduleHandler(
	service studentScheduleLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur de l'emploi du temps élève est requis")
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
		slots, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture de l'emploi du temps élève indisponible",
				"error_type", errorType(err),
				"error", err.Error())
			writeAccountError(w, stdhttp.StatusInternalServerError, "schedule_unavailable")
			return
		}

		response := studentScheduleResponse{
			Slots: make([]studentScheduleSlotResponse, 0, len(slots)),
		}
		for _, slot := range slots {
			response.Slots = append(response.Slots, studentScheduleSlotResponse{
				ID:        slot.ID,
				ClassID:   slot.ClassID,
				ClassName: slot.ClassName,
				Subject:   slot.Subject,
				Teacher:   slot.Teacher,
				Weekday:   slot.Weekday,
				Time:      slot.Time,
				Room:      slot.Room,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}
