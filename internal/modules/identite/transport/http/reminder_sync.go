package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strconv"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const maxReminderSyncBody = 128 << 10

type reminderSyncUseCase interface {
	Push(
		context.Context,
		application.Principal,
		[]application.ReminderSyncOperation,
	) ([]application.ReminderSyncResult, int64, error)
	Pull(
		context.Context,
		application.Principal,
		int64,
		int,
	) ([]application.ReminderSyncChange, int64, error)
}

type reminderSyncPushRequest struct {
	Operations []application.ReminderSyncOperation `json:"operations"`
}

func NewReminderSyncPushHandler(
	service reminderSyncUseCase,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service de synchronisation des rappels est requis")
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
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}

		r.Body = stdhttp.MaxBytesReader(w, r.Body, maxReminderSyncBody)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var request reminderSyncPushRequest
		if err := decoder.Decode(&request); err != nil {
			var maxBytesError *stdhttp.MaxBytesError
			if errors.As(err, &maxBytesError) {
				writeAccountError(w, stdhttp.StatusRequestEntityTooLarge, "request_too_large")
				return
			}
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			var maxBytesError *stdhttp.MaxBytesError
			if errors.As(err, &maxBytesError) {
				writeAccountError(w, stdhttp.StatusRequestEntityTooLarge, "request_too_large")
			} else {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			}
			return
		}

		results, cursor, err := service.Push(r.Context(), principal, request.Operations)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrInvalidReminderSync):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		case errors.Is(err, application.ErrReminderSyncOperationIDReused):
			writeAccountError(w, stdhttp.StatusConflict, "operation_id_reused")
		case err != nil:
			logger.Error("synchronisation des rappels indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "reminder_sync_failed")
		default:
			writeTeacherJSON(w, stdhttp.StatusOK, map[string]any{
				"results": results,
				"cursor":  cursor,
			})
		}
	}, nil
}

func NewReminderSyncPullHandler(
	service reminderSyncUseCase,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service de synchronisation des rappels est requis")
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

		cursor, err := parseSyncCursor(r.URL.Query().Get("cursor"))
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		limit, err := parseSyncLimit(r.URL.Query().Get("limit"))
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}

		changes, nextCursor, err := service.Pull(r.Context(), principal, cursor, limit)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrInvalidReminderSync):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		case err != nil:
			logger.Error("lecture des changements de rappels indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "reminder_sync_failed")
		default:
			writeTeacherJSON(w, stdhttp.StatusOK, map[string]any{
				"changes":     changes,
				"next_cursor": nextCursor,
			})
		}
	}, nil
}

func parseSyncCursor(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	return strconv.ParseInt(value, 10, 64)
}

func parseSyncLimit(value string) (int, error) {
	if value == "" {
		return 100, nil
	}
	return strconv.Atoi(value)
}
