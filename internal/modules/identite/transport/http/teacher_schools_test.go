package http

import (
	"context"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherSchoolAdderStub struct {
	school application.TeacherSchool
	err    error
	code   string
	calls  int
}

func (s *teacherSchoolAdderStub) Execute(
	_ context.Context,
	_ application.Principal,
	code string,
) (application.TeacherSchool, error) {
	s.calls++
	s.code = code
	return s.school, s.err
}

type teacherSchoolListerStub struct {
	schools []application.TeacherSchool
	err     error
	calls   int
}

func (s *teacherSchoolListerStub) Execute(
	context.Context,
	application.Principal,
) ([]application.TeacherSchool, error) {
	s.calls++
	return s.schools, s.err
}

func TestAddTeacherSchoolHTTPReturnsAddedSchool(t *testing.T) {
	service := &teacherSchoolAdderStub{
		school: application.TeacherSchool{ID: "school-id", Name: "Lycée test"},
	}
	handler, err := NewAddTeacherSchoolHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/schools",
		strings.NewReader(`{"teacher_code":"ABCD-EFGH"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated ||
		!strings.Contains(response.Body.String(), `"id":"school-id"`) ||
		!strings.Contains(response.Body.String(), `"name":"Lycée test"`) ||
		service.code != "ABCD-EFGH" || service.calls != 1 {
		t.Fatalf("réponse inattendue: %d %s appels=%d code=%q",
			response.Code, response.Body.String(), service.calls, service.code)
	}
}

func TestAddTeacherSchoolHTTPMapsInvalidAndDuplicateCodes(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "code invalide", err: application.ErrInvalidTeacherCode, status: stdhttp.StatusUnprocessableEntity, code: "invalid_teacher_code"},
		{name: "école déjà rattachée", err: application.ErrTeacherSchoolAlreadyAssigned, status: stdhttp.StatusConflict, code: "school_already_assigned"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &teacherSchoolAdderStub{err: test.err}
			handler, err := NewAddTeacherSchoolHandler(service, nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(
				stdhttp.MethodPost,
				"/api/v1/teachers/schools",
				strings.NewReader(`{"teacher_code":"ABCD-EFGH"}`),
			)
			request.Header.Set("Content-Type", "application/json")
			request = request.WithContext(context.WithValue(
				request.Context(),
				principalContextKey{},
				validTestPrincipal(t),
			))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestListTeacherSchoolsHTTPReturnsOnlySchoolRecords(t *testing.T) {
	service := &teacherSchoolListerStub{
		schools: []application.TeacherSchool{
			{ID: "school-id", Name: "Lycée test"},
		},
	}
	handler, err := NewListTeacherSchoolsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/teachers/schools", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusOK ||
		!strings.Contains(response.Body.String(), `"schools":[{"id":"school-id","name":"Lycée test"}]`) ||
		service.calls != 1 {
		t.Fatalf("réponse inattendue: %d %s appels=%d", response.Code, response.Body.String(), service.calls)
	}
}
