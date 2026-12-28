package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/communication/application"
)

type studentClassAnnouncementCounter interface {
	Execute(context.Context, application.StudentActor) (int64, error)
}

type studentClassAnnouncementReadMarker interface {
	Execute(context.Context, application.StudentActor, string) error
}

type studentActorResolver func(*stdhttp.Request) (application.StudentActor, bool)

type unreadClassAnnouncementCountResponse struct {
	Count int64 `json:"count"`
}

func NewStudentClassAnnouncementHandlers(
	counter studentClassAnnouncementCounter,
	readMarker studentClassAnnouncementReadMarker,
	resolveActor studentActorResolver,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, stdhttp.HandlerFunc, error) {
	if counter == nil {
		return nil, nil, errors.New("le compteur des annonces non lues est requis")
	}
	if readMarker == nil {
		return nil, nil, errors.New("l'enregistreur des lectures d'annonces est requis")
	}
	if resolveActor == nil {
		return nil, nil, errors.New("le résolveur de l'élève connecté est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	countHandler := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		actor, ok := resolveActor(r)
		if !ok {
			writeError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		count, err := counter.Execute(r.Context(), actor)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("comptage des annonces élève indisponible", "error", err.Error())
			writeError(w, stdhttp.StatusInternalServerError, "unread_count_unavailable")
			return
		}
		writeJSON(w, stdhttp.StatusOK, unreadClassAnnouncementCountResponse{Count: count})
	}

	markReadHandler := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		actor, ok := resolveActor(r)
		if !ok {
			writeError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		err := readMarker.Execute(
			r.Context(),
			actor,
			chi.URLParam(r, "announcementId"),
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeError(w, stdhttp.StatusForbidden, "student_role_required")
		case errors.Is(err, application.ErrClassAnnouncementNotFound):
			writeError(w, stdhttp.StatusNotFound, "class_announcement_not_found")
		case err != nil:
			logger.Error("enregistrement de lecture d'annonce indisponible", "error", err.Error())
			writeError(w, stdhttp.StatusInternalServerError, "announcement_read_unavailable")
		default:
			w.WriteHeader(stdhttp.StatusNoContent)
		}
	}

	return countHandler, markReadHandler, nil
}

func writeJSON(w stdhttp.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("écriture de la réponse JSON impossible", "error", err.Error())
	}
}

func writeError(w stdhttp.ResponseWriter, status int, code string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: code})
}
