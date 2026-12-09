package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/famille/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/famille/domain"
)

type consentServiceStub struct {
	invitation    application.Invitation
	readCalls     int
	decisionCalls int
}

func (s *consentServiceStub) Status(context.Context, application.Actor) (application.ConsentRecord, domaine.ConsentStatus, error) {
	return application.ConsentRecord{}, domaine.ConsentNoGuardian, nil
}

func (s *consentServiceStub) CreateOrRenew(context.Context, application.Actor) (application.Invitation, string, error) {
	return application.Invitation{}, "", nil
}

func (s *consentServiceStub) ReadPublicInvitation(context.Context, string) (application.Invitation, error) {
	s.readCalls++
	return s.invitation, nil
}

func (s *consentServiceStub) Decide(context.Context, application.Actor, string, string) (application.DecisionResult, error) {
	s.decisionCalls++
	return application.DecisionResult{}, nil
}

func TestPublicInvitationReadDoesNotRecordConsent(t *testing.T) {
	service := &consentServiceStub{
		invitation: application.Invitation{
			ID:          "request-id",
			FirstName:   "Awa",
			LastName:    "Test",
			Status:      domaine.ConsentPending,
			RequestedAt: time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC),
			ExpiresAt:   time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC),
		},
	}
	_, _, read, _, err := NewConsentHandlers(
		service,
		func(*stdhttp.Request) (application.Actor, bool) { return application.Actor{}, false },
		slog.Default(),
	)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/parental-consents/reference", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("reference", "opaque-reference")
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	response := httptest.NewRecorder()
	read.ServeHTTP(response, request)

	var body consentInvitationResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusOK ||
		body.Status != domaine.ConsentPending ||
		body.Child.FirstName != "Awa" ||
		response.Header().Get("Cache-Control") != "no-store" ||
		service.readCalls != 1 ||
		service.decisionCalls != 0 {
		t.Fatalf("la consultation ne doit jamais approuver: code=%d body=%s service=%+v",
			response.Code, response.Body.String(), service)
	}
}

func TestDecisionRejectsUnknownFieldsAndInvalidDecision(t *testing.T) {
	service := &consentServiceStub{}
	_, _, _, decide, err := NewConsentHandlers(
		service,
		func(*stdhttp.Request) (application.Actor, bool) {
			return application.Actor{UserID: "b9de4ed0-9f06-4c8f-a5e2-d19bf980bf11", Roles: []string{"parent"}}, true
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, body := range []string{
		`{"decision":"accepted","unexpected":true}`,
		`{"decision":"scanned"}`,
	} {
		request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/parental-consents/reference/decision", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		decide.ServeHTTP(response, request)
		if response.Code != stdhttp.StatusBadRequest || service.decisionCalls != 0 {
			t.Fatalf("entrée invalide acceptée: code=%d body=%s service=%+v", response.Code, response.Body.String(), service)
		}
	}
}
