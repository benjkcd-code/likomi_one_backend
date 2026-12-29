package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentFeedReader interface {
	Execute(context.Context, application.Principal, ...*int64) (application.StudentFeedChanges, error)
	ListTombstones(context.Context, application.Principal) ([]application.StudentFeedTombstone, error)
}

type studentFeedChangeResponse struct {
	ClassID   string    `json:"class_id"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
}

type studentFeedTombstoneResponse struct {
	ClassID   string    `json:"class_id"`
	Scope     string    `json:"scope"`
	EntityID  string    `json:"entity_id"`
	DeletedAt time.Time `json:"deleted_at"`
}

type studentFeedAlertResponse struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	ClassID   string    `json:"class_id"`
}

type studentFeedResponse struct {
	Changes struct {
		Notes        []studentFeedChangeResponse    `json:"notes"`
		Documents    []studentFeedChangeResponse    `json:"documents"`
		Chapters     []studentFeedChangeResponse    `json:"chapters"`
		Agenda       []studentFeedChangeResponse    `json:"agenda"`
		Alerts       []studentFeedAlertResponse     `json:"alerts"`
		AlertsCursor int64                          `json:"alerts_cursor"`
		Tombstones   []studentFeedTombstoneResponse `json:"tombstones"`
	} `json:"changes"`
}

func NewStudentFeedChangesHandler(
	service studentFeedReader,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur du flux élève est requis")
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
		var alertsAfter *int64
		if rawCursor := r.URL.Query().Get("alerts_after"); rawCursor != "" {
			cursor, err := strconv.ParseInt(rawCursor, 10, 64)
			if err != nil || cursor < 0 {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_alert_cursor")
				return
			}
			alertsAfter = &cursor
		}
		changes, err := service.Execute(r.Context(), principal, alertsAfter)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture du flux élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "student_feed_unavailable")
			return
		}

		response := studentFeedResponse{}
		response.Changes.Notes = make([]studentFeedChangeResponse, 0, len(changes.Notes))
		response.Changes.Documents = make([]studentFeedChangeResponse, 0, len(changes.Documents))
		response.Changes.Chapters = make([]studentFeedChangeResponse, 0, len(changes.Chapters))
		response.Changes.Agenda = make([]studentFeedChangeResponse, 0, len(changes.Agenda))
		response.Changes.Alerts = make([]studentFeedAlertResponse, 0, len(changes.Alerts))
		response.Changes.Tombstones = make([]studentFeedTombstoneResponse, 0)
		response.Changes.AlertsCursor = changes.AlertsCursor
		appendChanges := func(dst *[]studentFeedChangeResponse, src []application.StudentFeedChange) {
			for _, change := range src {
				*dst = append(*dst, studentFeedChangeResponse{
					ClassID: change.ClassID, Revision: change.Revision, UpdatedAt: change.UpdatedAt,
				})
			}
		}
		appendChanges(&response.Changes.Notes, changes.Notes)
		appendChanges(&response.Changes.Documents, changes.Documents)
		appendChanges(&response.Changes.Chapters, changes.Chapters)
		appendChanges(&response.Changes.Agenda, changes.Agenda)
		for _, alert := range changes.Alerts {
			response.Changes.Alerts = append(response.Changes.Alerts, studentFeedAlertResponse{
				ID: alert.ID, Type: alert.Type, Message: alert.Message,
				CreatedAt: alert.CreatedAt, ClassID: alert.ClassID,
			})
		}
		etagBytes, err := json.Marshal(struct {
			Revisions    []application.StudentFeedRevision
			AlertsCursor int64
		}{
			Revisions:    changes.Revisions,
			AlertsCursor: changes.AlertsLatestCursor,
		})
		if err != nil {
			writeAccountError(w, stdhttp.StatusInternalServerError, "student_feed_unavailable")
			return
		}
		sum := sha256.Sum256(etagBytes)
		etag := `"` + hex.EncodeToString(sum[:]) + `"`

		w.Header().Set("Cache-Control", "private, no-cache, max-age=0")
		w.Header().Add("Vary", "Authorization")
		w.Header().Set("ETag", etag)
		alertsCaughtUp := alertsAfter == nil ||
			*alertsAfter >= changes.AlertsLatestCursor
		if alertsCaughtUp && ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(stdhttp.StatusNotModified)
			return
		}

		tombstones, err := service.ListTombstones(r.Context(), principal)
		if err != nil {
			logger.Error("lecture des suppressions du flux élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "student_feed_unavailable")
			return
		}
		for _, tombstone := range tombstones {
			response.Changes.Tombstones = append(response.Changes.Tombstones, studentFeedTombstoneResponse{
				ClassID: tombstone.ClassID, Scope: tombstone.Scope,
				EntityID: tombstone.EntityID, DeletedAt: tombstone.DeletedAt,
			})
		}

		body, err := json.Marshal(response)
		if err != nil {
			writeAccountError(w, stdhttp.StatusInternalServerError, "student_feed_unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(stdhttp.StatusOK)
		_, _ = w.Write(body)
	}, nil
}

func ifNoneMatchMatches(header, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	for _, candidate := range splitEntityTags(header) {
		candidate = strings.TrimPrefix(candidate, "W/")
		candidate = strings.TrimSpace(candidate)
		if candidate == etag {
			return true
		}
	}
	return false
}

func splitEntityTags(header string) []string {
	tags := make([]string, 0, 1)
	start := 0
	quoted := false
	for index, char := range header {
		if char == '"' {
			quoted = !quoted
		} else if char == ',' && !quoted {
			tags = append(tags, strings.TrimSpace(header[start:index]))
			start = index + 1
		}
	}
	tags = append(tags, strings.TrimSpace(header[start:]))
	return tags
}
