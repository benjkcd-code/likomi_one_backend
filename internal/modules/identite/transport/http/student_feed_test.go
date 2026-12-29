package http

import (
	"context"
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentFeedServiceStub struct {
	changes        application.StudentFeedChanges
	tombstones     []application.StudentFeedTombstone
	err            error
	tombstoneCalls int
}

func (s *studentFeedServiceStub) Execute(
	_ context.Context,
	_ application.Principal,
	_ ...*int64,
) (application.StudentFeedChanges, error) {
	return s.changes, s.err
}

func (s *studentFeedServiceStub) ListTombstones(
	_ context.Context,
	_ application.Principal,
) ([]application.StudentFeedTombstone, error) {
	s.tombstoneCalls++
	return s.tombstones, s.err
}

func TestStudentFeedChangesHTTPGeneratesETagAndReturnsNotModified(t *testing.T) {
	service := &studentFeedServiceStub{changes: application.StudentFeedChanges{
		Notes: []application.StudentFeedChange{{
			ClassID:   "11111111-1111-4111-8111-111111111111",
			Revision:  12,
			UpdatedAt: time.Date(2026, 12, 28, 10, 30, 0, 0, time.UTC),
		}},
		Documents: []application.StudentFeedChange{},
		Chapters:  []application.StudentFeedChange{},
		Agenda:    []application.StudentFeedChange{},
		Alerts: []application.StudentFeedAlert{{
			ID:      "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			ClassID: "11111111-1111-4111-8111-111111111111",
			Type:    "room_change", Message: "La salle a changé : B12.",
			CreatedAt: time.Date(2026, 12, 28, 10, 30, 0, 0, time.UTC),
		}},
		AlertsCursor:       4,
		AlertsLatestCursor: 4,
		Revisions: []application.StudentFeedRevision{{
			ClassID:            "11111111-1111-4111-8111-111111111111",
			MembershipRevision: 31,
			Scope:              application.FeedScopeNotes,
			Revision:           12,
			UpdatedAt:          time.Date(2026, 12, 28, 10, 30, 0, 0, time.UTC),
		}},
	}}
	handler, err := NewStudentFeedChangesHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}

	firstRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes", nil)
	firstRequest = firstRequest.WithContext(context.WithValue(
		firstRequest.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	firstResponse := httptest.NewRecorder()
	handler(firstResponse, firstRequest)
	if firstResponse.Code != stdhttp.StatusOK {
		t.Fatalf("statut initial = %d (%s)", firstResponse.Code, firstResponse.Body.String())
	}
	if firstResponse.Header().Get("ETag") == "" {
		t.Fatal("ETag absent")
	}
	var body studentFeedResponse
	if err := json.Unmarshal(firstResponse.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Changes.Notes) != 1 || body.Changes.Notes[0].Revision != 12 {
		t.Fatalf("réponse inattendue: %+v", body)
	}
	if len(body.Changes.Alerts) != 1 ||
		body.Changes.Alerts[0].ID != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" ||
		body.Changes.Alerts[0].Type != "room_change" ||
		body.Changes.Alerts[0].Message != "La salle a changé : B12." ||
		body.Changes.Alerts[0].ClassID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("alerte JSON absente ou incomplète: %+v", body.Changes.Alerts)
	}
	if body.Changes.AlertsCursor != 4 {
		t.Fatalf("curseur des alertes = %d, attendu 4", body.Changes.AlertsCursor)
	}

	secondRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes?alerts_after=4", nil)
	secondRequest.Header.Set("If-None-Match", "W/"+firstResponse.Header().Get("ETag"))
	secondRequest = secondRequest.WithContext(context.WithValue(
		secondRequest.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	secondResponse := httptest.NewRecorder()
	handler(secondResponse, secondRequest)
	if secondResponse.Code != stdhttp.StatusNotModified {
		t.Fatalf("statut avec ETag faible = %d", secondResponse.Code)
	}
	if service.tombstoneCalls != 1 {
		t.Fatalf("lecture des tombstones après 304 = %d, attendu 1", service.tombstoneCalls)
	}

	service.changes.Alerts[0].Message = "La salle a changé : C03."
	service.changes.AlertsCursor = 5
	service.changes.AlertsLatestCursor = 5
	alertRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes?alerts_after=5", nil)
	alertRequest.Header.Set("If-None-Match", firstResponse.Header().Get("ETag"))
	alertRequest = alertRequest.WithContext(context.WithValue(
		alertRequest.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	alertResponse := httptest.NewRecorder()
	handler(alertResponse, alertRequest)
	if alertResponse.Code != stdhttp.StatusOK ||
		alertResponse.Header().Get("ETag") == firstResponse.Header().Get("ETag") {
		t.Fatalf("l'alerte modifiée n'invalide pas l'ETag: %d", alertResponse.Code)
	}

	service.changes.Revisions[0].Revision++
	thirdRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes?alerts_after=5", nil)
	thirdRequest.Header.Set("If-None-Match", alertResponse.Header().Get("ETag"))
	thirdRequest = thirdRequest.WithContext(context.WithValue(
		thirdRequest.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	thirdResponse := httptest.NewRecorder()
	handler(thirdResponse, thirdRequest)
	if thirdResponse.Code != stdhttp.StatusOK ||
		thirdResponse.Header().Get("ETag") == alertResponse.Header().Get("ETag") {
		t.Fatalf("révision modifiée non détectée: %d, ETag=%q", thirdResponse.Code, thirdResponse.Header().Get("ETag"))
	}

	service.changes.Revisions[0].MembershipRevision++
	fourthRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes", nil)
	fourthRequest.Header.Set("If-None-Match", thirdResponse.Header().Get("ETag"))
	fourthRequest = fourthRequest.WithContext(context.WithValue(
		fourthRequest.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	fourthResponse := httptest.NewRecorder()
	handler(fourthResponse, fourthRequest)
	if fourthResponse.Code != stdhttp.StatusOK ||
		fourthResponse.Header().Get("ETag") == thirdResponse.Header().Get("ETag") {
		t.Fatalf("changement d'appartenance non détecté: %d, ETag=%q",
			fourthResponse.Code, fourthResponse.Header().Get("ETag"))
	}
}

func TestStudentFeedChangesHTTPRejectsTeacherAndUnauthenticated(t *testing.T) {
	handler, err := NewStudentFeedChangesHandler(&studentFeedServiceStub{
		err: application.ErrStudentRoleRequired,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	teacherRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes", nil)
	teacherRequest = teacherRequest.WithContext(context.WithValue(
		teacherRequest.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	teacherResponse := httptest.NewRecorder()
	handler(teacherResponse, teacherRequest)
	if teacherResponse.Code != stdhttp.StatusForbidden ||
		!strings.Contains(teacherResponse.Body.String(), "student_role_required") {
		t.Fatalf("réponse enseignant inattendue: %d (%s)", teacherResponse.Code, teacherResponse.Body.String())
	}

	anonymousRequest := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/changes", nil)
	anonymousResponse := httptest.NewRecorder()
	handler(anonymousResponse, anonymousRequest)
	if anonymousResponse.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut anonyme inattendu: %d", anonymousResponse.Code)
	}
}

func TestIfNoneMatchAcceptsListsAndWeakTags(t *testing.T) {
	if !ifNoneMatchMatches(`"other,tag", W/"current"`, `"current"`) {
		t.Fatal("la liste d'ETags faibles doit correspondre")
	}
	if !ifNoneMatchMatches("*", `"current"`) {
		t.Fatal("le wildcard doit correspondre")
	}
	if ifNoneMatchMatches(`"other"`, `"current"`) {
		t.Fatal("un ETag différent ne doit pas correspondre")
	}
}
