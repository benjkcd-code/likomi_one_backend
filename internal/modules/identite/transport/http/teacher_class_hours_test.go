package http

import (
	"context"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassAnnualHoursStub struct {
	classID string
	hours   int
	err     error
	calls   int
}

func (s *teacherClassAnnualHoursStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID string,
	annualHours int,
) error {
	s.calls++
	s.classID = classID
	s.hours = annualHours
	if annualHours < 1 || annualHours > 2000 {
		return application.ErrInvalidTeacherClassHours
	}
	return s.err
}

func TestTeacherClassAnnualHoursHTTPStoresValue(t *testing.T) {
	service := &teacherClassAnnualHoursStub{}
	handler, err := NewTeacherClassAnnualHoursHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/hours",
		strings.NewReader(`{"annual_hours":840}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		routeContext,
	))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusNoContent || service.calls != 1 ||
		service.classID != httpDetailClassID || service.hours != 840 {
		t.Fatalf("réponse inattendue: %d %s appels=%d service=%+v",
			response.Code, response.Body.String(), service.calls, service)
	}
}

func TestTeacherClassAnnualHoursHTTPRejectsInvalidBody(t *testing.T) {
	service := &teacherClassAnnualHoursStub{}
	handler, err := NewTeacherClassAnnualHoursHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{}`,
		`{"annual_hours":0}`,
		`{"annual_hours":2001}`,
		`{"annual_hours":840,"unexpected":true}`,
	} {
		request := httptest.NewRequest(
			stdhttp.MethodPut,
			"/api/v1/teachers/classes/"+httpDetailClassID+"/hours",
			strings.NewReader(body),
		)
		request.Header.Set("Content-Type", "application/json")
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add("classId", httpDetailClassID)
		request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
		request = request.WithContext(context.WithValue(
			request.Context(),
			principalContextKey{},
			validTestPrincipal(t),
		))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != stdhttp.StatusBadRequest {
			t.Fatalf("corps %s: statut=%d body=%s", body, response.Code, response.Body.String())
		}
	}
	if service.calls != 2 {
		t.Fatalf("nombre d'heures invalides non vérifié par le service: %d", service.calls)
	}
}
