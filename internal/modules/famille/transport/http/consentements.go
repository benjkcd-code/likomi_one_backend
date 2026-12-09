package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/famille/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/famille/domain"
)

const maxConsentDecisionBody = 4096

type consentService interface {
	Status(context.Context, application.Actor) (application.ConsentRecord, domaine.ConsentStatus, error)
	CreateOrRenew(context.Context, application.Actor) (application.Invitation, string, error)
	ReadPublicInvitation(context.Context, string) (application.Invitation, error)
	Decide(context.Context, application.Actor, string, string) (application.DecisionResult, error)
}

type actorReader func(*stdhttp.Request) (application.Actor, bool)

type consentStatusResponse struct {
	Status      domaine.ConsentStatus `json:"status"`
	RequestID   string                `json:"request_id,omitempty"`
	RequestedAt string                `json:"requested_at,omitempty"`
	ExpiresAt   string                `json:"expires_at,omitempty"`
}

type consentReferenceResponse struct {
	RequestID string `json:"request_id"`
	Reference string `json:"reference"`
	Status    string `json:"status"`
	ExpiresAt string `json:"expires_at"`
}

type consentInvitationResponse struct {
	RequestID   string                `json:"request_id"`
	Child       consentChildResponse  `json:"child"`
	Status      domaine.ConsentStatus `json:"status"`
	RequestedAt string                `json:"requested_at"`
	ExpiresAt   string                `json:"expires_at"`
	Scope       string                `json:"scope"`
}

type consentChildResponse struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type consentDecisionRequest struct {
	Decision string `json:"decision"`
}

type consentDecisionResponse struct {
	RequestID string                `json:"request_id"`
	Status    domaine.ConsentStatus `json:"status"`
	DecidedAt string                `json:"decided_at"`
}

func NewConsentHandlers(
	service consentService,
	readActor actorReader,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, stdhttp.HandlerFunc, stdhttp.HandlerFunc, stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, nil, nil, nil, errors.New("le service de consentement est requis")
	}
	if readActor == nil {
		return nil, nil, nil, nil, errors.New("le lecteur du principal est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	status := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		actor, ok := readActor(r)
		if !ok {
			writeConsentError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		record, state, err := service.Status(r.Context(), actor)
		if writeConsentErrorFrom(w, err, logger, "lecture du statut parental") {
			return
		}
		response := consentStatusResponse{Status: state, RequestID: record.ID}
		if !record.RequestedAt.IsZero() {
			response.RequestedAt = record.RequestedAt.UTC().Format(time.RFC3339Nano)
		}
		if record.ExpiresAt != nil {
			response.ExpiresAt = record.ExpiresAt.UTC().Format(time.RFC3339Nano)
		}
		writeConsentJSON(w, stdhttp.StatusOK, response)
	}

	create := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		actor, ok := readActor(r)
		if !ok {
			writeConsentError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		invitation, reference, err := service.CreateOrRenew(r.Context(), actor)
		if writeConsentErrorFrom(w, err, logger, "création de demande parentale") {
			return
		}
		writeConsentJSON(w, stdhttp.StatusCreated, consentReferenceResponse{
			RequestID: invitation.ID,
			Reference: reference,
			Status:    string(invitation.Status),
			ExpiresAt: invitation.ExpiresAt.UTC().Format(time.RFC3339Nano),
		})
	}

	read := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		invitation, err := service.ReadPublicInvitation(r.Context(), chi.URLParam(r, "reference"))
		if writeConsentErrorFrom(w, err, logger, "consultation d'une demande parentale") {
			return
		}
		writeConsentJSON(w, stdhttp.StatusOK, consentInvitationResponse{
			RequestID: invitation.ID,
			Child: consentChildResponse{
				FirstName: invitation.FirstName,
				LastName:  invitation.LastName,
			},
			Status:      invitation.Status,
			RequestedAt: invitation.RequestedAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:   invitation.ExpiresAt.UTC().Format(time.RFC3339Nano),
			Scope:       "Utilisation des fonctionnalités de Likomi One nécessitant une autorisation parentale.",
		})
	}

	decide := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		actor, ok := readActor(r)
		if !ok {
			writeConsentError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		request, ok := decodeConsentDecision(w, r)
		if !ok {
			return
		}
		result, err := service.Decide(
			r.Context(),
			actor,
			chi.URLParam(r, "reference"),
			request.Decision,
		)
		if writeConsentErrorFrom(w, err, logger, "décision parentale") {
			return
		}
		writeConsentJSON(w, stdhttp.StatusOK, consentDecisionResponse{
			RequestID: result.ID,
			Status:    result.Status,
			DecidedAt: result.DecidedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return status, create, read, decide, nil
}

func decodeConsentDecision(w stdhttp.ResponseWriter, r *stdhttp.Request) (consentDecisionRequest, bool) {
	if mediaType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0])); mediaType != "application/json" {
		writeConsentError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
		return consentDecisionRequest{}, false
	}
	r.Body = stdhttp.MaxBytesReader(w, r.Body, maxConsentDecisionBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request consentDecisionRequest
	if err := decoder.Decode(&request); err != nil {
		writeConsentError(w, stdhttp.StatusBadRequest, "invalid_request")
		return consentDecisionRequest{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeConsentError(w, stdhttp.StatusBadRequest, "invalid_request")
		return consentDecisionRequest{}, false
	}
	if _, err := domaine.ParseDecision(request.Decision); err != nil {
		writeConsentError(w, stdhttp.StatusBadRequest, "invalid_request")
		return consentDecisionRequest{}, false
	}
	return request, true
}

func writeConsentErrorFrom(w stdhttp.ResponseWriter, err error, logger *slog.Logger, action string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, application.ErrUnauthenticated):
		writeConsentError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrStudentRoleRequired):
		writeConsentError(w, stdhttp.StatusForbidden, "student_role_required")
	case errors.Is(err, application.ErrParentRoleRequired):
		writeConsentError(w, stdhttp.StatusForbidden, "parent_role_required")
	case errors.Is(err, application.ErrGuardianNotVerified):
		writeConsentError(w, stdhttp.StatusForbidden, "verified_parent_link_required")
	case errors.Is(err, application.ErrConsentNotFound), errors.Is(err, domaine.ErrInvalidConsentReference):
		writeConsentError(w, stdhttp.StatusNotFound, "consent_not_found")
	case errors.Is(err, application.ErrConsentExpired):
		writeConsentError(w, stdhttp.StatusGone, "consent_expired")
	case errors.Is(err, application.ErrConsentConflict), errors.Is(err, application.ErrConsentAlreadyGranted):
		writeConsentError(w, stdhttp.StatusConflict, "consent_decision_conflict")
	case errors.Is(err, domaine.ErrInvalidDecision):
		writeConsentError(w, stdhttp.StatusBadRequest, "invalid_request")
	default:
		logger.Error(action+" indisponible", "error_type", fmt.Sprintf("%T", err))
		writeConsentError(w, stdhttp.StatusInternalServerError, "consent_unavailable")
	}
	return true
}

func writeConsentError(w stdhttp.ResponseWriter, status int, code string) {
	writeConsentJSON(w, status, map[string]string{"error": code})
}

func writeConsentJSON(w stdhttp.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
