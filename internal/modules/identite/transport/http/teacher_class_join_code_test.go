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

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type joinCodeStub struct {
	result application.JoinCodeResult
	err    error
	class  string
}

func (s *joinCodeStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID string,
) (application.JoinCodeResult, error) {
	s.class = classID
	return s.result, s.err
}

func TestTeacherClassJoinCodeHTTPRendLeNouveauCode(t *testing.T) {
	service := &joinCodeStub{result: application.JoinCodeResult{
		JoinCode:  "ZX9Y-4PLM",
		ExpiresAt: time.Date(2027, 2, 14, 12, 30, 25, 0, time.UTC),
	}}
	handler, err := NewTeacherClassJoinCodeHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler(response, joinCodeRequest(t))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.class != httpDetailClassID {
		t.Fatalf("classe transmise: %q", service.class)
	}
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body["join_code"] != "ZX9Y-4PLM" {
		t.Fatalf("code inattendu: %q", body["join_code"])
	}
	if body["expires_at"] != "2027-02-14T12:30:25Z" {
		t.Fatalf("expiration inattendue: %q", body["expires_at"])
	}
}

func TestTeacherClassJoinCodeHTTPCacheUneClasseEtrangere(t *testing.T) {
	handler, err := NewTeacherClassJoinCodeHandler(
		&joinCodeStub{err: application.ErrTeacherCourseNotFound},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler(response, joinCodeRequest(t))

	if response.Code != stdhttp.StatusNotFound {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	var body map[string]string
	_ = json.Unmarshal(response.Body.Bytes(), &body)
	if body["error"] != "class_not_found" {
		t.Fatalf("code inattendu: %q", body["error"])
	}
}

func TestTeacherClassJoinCodeHTTPExigeUneSession(t *testing.T) {
	handler, err := NewTeacherClassJoinCodeHandler(&joinCodeStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/join-code",
		strings.NewReader(""),
	)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))

	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func joinCodeRequest(t *testing.T) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/join-code",
		strings.NewReader(""),
	)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		routeContext,
	))
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}
