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

type teacherClassSubjectAnnualHoursStub struct {
	classID   string
	subjectID string
	hours     int
	calls     int
}

func (s *teacherClassSubjectAnnualHoursStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID, subjectID string,
	hours int,
) error {
	s.calls++
	s.classID = classID
	s.subjectID = subjectID
	s.hours = hours
	return nil
}

func TestTeacherClassSubjectAnnualHoursHTTPStoresValue(t *testing.T) {
	service := &teacherClassSubjectAnnualHoursStub{}
	handler, err := NewTeacherClassSubjectAnnualHoursHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/subjects/"+httpTestCourseID+"/hours",
		strings.NewReader(`{"annual_hours":840}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	routeContext.URLParams.Add("subjectId", httpTestCourseID)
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
		service.classID != httpDetailClassID ||
		service.subjectID != httpTestCourseID ||
		service.hours != 840 {
		t.Fatalf("réponse inattendue: %d %s service=%+v",
			response.Code, response.Body.String(), service)
	}
}
