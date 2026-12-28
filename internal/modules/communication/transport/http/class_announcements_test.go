package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/communication/application"
)

const (
	httpStudentID      = "00000000-0000-4000-8000-000000000001"
	httpAnnouncementID = "00000000-0000-4000-8000-000000000002"
)

type studentClassAnnouncementCounterStub struct {
	count int64
	err   error
	actor application.StudentActor
}

func (stub *studentClassAnnouncementCounterStub) Execute(
	_ context.Context,
	actor application.StudentActor,
) (int64, error) {
	stub.actor = actor
	return stub.count, stub.err
}

type studentClassAnnouncementReadMarkerStub struct {
	err            error
	actor          application.StudentActor
	announcementID string
}

func (stub *studentClassAnnouncementReadMarkerStub) Execute(
	_ context.Context,
	actor application.StudentActor,
	announcementID string,
) error {
	stub.actor = actor
	stub.announcementID = announcementID
	return stub.err
}

func TestStudentClassAnnouncementCountHTTP(t *testing.T) {
	counter := &studentClassAnnouncementCounterStub{count: 3}
	marker := &studentClassAnnouncementReadMarkerStub{}
	countHandler, _, err := NewStudentClassAnnouncementHandlers(
		counter,
		marker,
		func(*stdhttp.Request) (application.StudentActor, bool) {
			return application.StudentActor{
				UserID: httpStudentID,
				Roles:  []string{"student"},
			}, true
		},
		slog.Default(),
	)
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	countHandler.ServeHTTP(response, httptest.NewRequest(stdhttp.MethodGet, "/", nil))

	var body unreadClassAnnouncementCountResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusOK || body.Count != 3 ||
		counter.actor.UserID != httpStudentID {
		t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
	}
}

func TestStudentClassAnnouncementReadHTTPUsesPathAndReturnsNoContent(t *testing.T) {
	counter := &studentClassAnnouncementCounterStub{}
	marker := &studentClassAnnouncementReadMarkerStub{}
	_, markHandler, err := NewStudentClassAnnouncementHandlers(
		counter,
		marker,
		func(*stdhttp.Request) (application.StudentActor, bool) {
			return application.StudentActor{
				UserID: httpStudentID,
				Roles:  []string{"student"},
			}, true
		},
		slog.Default(),
	)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(stdhttp.MethodPost, "/", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("announcementId", httpAnnouncementID)
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		routeContext,
	))
	response := httptest.NewRecorder()
	markHandler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusNoContent ||
		marker.actor.UserID != httpStudentID ||
		marker.announcementID != httpAnnouncementID {
		t.Fatalf("réponse inattendue: %d %s, marqueur=%+v", response.Code, response.Body.String(), marker)
	}
}

func TestStudentClassAnnouncementHandlersEnforceAuthenticationAndRole(t *testing.T) {
	counter := &studentClassAnnouncementCounterStub{
		count: 2,
		err:   application.ErrStudentRoleRequired,
	}
	marker := &studentClassAnnouncementReadMarkerStub{
		err: application.ErrStudentRoleRequired,
	}
	countHandler, markHandler, err := NewStudentClassAnnouncementHandlers(
		counter,
		marker,
		func(*stdhttp.Request) (application.StudentActor, bool) {
			return application.StudentActor{
				UserID: httpStudentID,
				Roles:  []string{"teacher"},
			}, true
		},
		slog.Default(),
	)
	if err != nil {
		t.Fatal(err)
	}

	countResponse := httptest.NewRecorder()
	countHandler.ServeHTTP(
		countResponse,
		httptest.NewRequest(stdhttp.MethodGet, "/", nil),
	)
	if countResponse.Code != stdhttp.StatusForbidden ||
		!strings.Contains(countResponse.Body.String(), "student_role_required") {
		t.Fatalf("le compteur doit refuser un professeur: %d %s", countResponse.Code, countResponse.Body.String())
	}

	unauthenticatedHandler, _, err := NewStudentClassAnnouncementHandlers(
		counter,
		marker,
		func(*stdhttp.Request) (application.StudentActor, bool) {
			return application.StudentActor{}, false
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	unauthenticatedResponse := httptest.NewRecorder()
	unauthenticatedHandler.ServeHTTP(
		unauthenticatedResponse,
		httptest.NewRequest(stdhttp.MethodGet, "/", nil),
	)
	if unauthenticatedResponse.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("le compteur doit exiger une session: %d", unauthenticatedResponse.Code)
	}

	markResponse := httptest.NewRecorder()
	markHandler.ServeHTTP(markResponse, httptest.NewRequest(stdhttp.MethodPost, "/", nil))
	if markResponse.Code != stdhttp.StatusForbidden {
		t.Fatalf("la lecture doit refuser un professeur: %d", markResponse.Code)
	}
}
