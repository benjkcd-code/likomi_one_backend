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

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const httpAttendanceStudentID = "aa111111-1111-4111-8111-111111111111"

type teacherClassAttendanceStub struct {
	records []application.TeacherClassAttendanceRecord
	date    string
	saved   []application.TeacherClassAttendanceRecord
	err     error
}

func (s *teacherClassAttendanceStub) Read(
	_ context.Context,
	_ application.Principal,
	_ string,
	date string,
) ([]application.TeacherClassAttendanceRecord, error) {
	s.date = date
	return s.records, s.err
}

func (s *teacherClassAttendanceStub) Replace(
	_ context.Context,
	_ application.Principal,
	_ string,
	date string,
	records []application.TeacherClassAttendanceRecord,
) error {
	s.date = date
	s.saved = records
	return s.err
}

func TestTeacherClassAttendanceHTTPReadsRecords(t *testing.T) {
	service := &teacherClassAttendanceStub{
		records: []application.TeacherClassAttendanceRecord{{
			StudentID: httpAttendanceStudentID,
			Status:    "present",
		}},
	}
	handler, err := NewTeacherClassAttendanceHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, newTeacherClassAttendanceHTTPRequest(t, stdhttp.MethodGet, ""))

	if response.Code != stdhttp.StatusOK || service.date != "2026-11-12" {
		t.Fatalf("réponse inattendue: %d date=%q (%s)", response.Code, service.date, response.Body.String())
	}
	var body teacherClassAttendanceResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if len(body.Records) != 1 ||
		body.Records[0].StudentID != httpAttendanceStudentID ||
		body.Records[0].Status != "present" {
		t.Fatalf("présences inattendues: %+v", body.Records)
	}
}

func TestTeacherClassAttendanceHTTPReplacesRecords(t *testing.T) {
	service := &teacherClassAttendanceStub{}
	handler, err := NewTeacherClassAttendanceHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := newTeacherClassAttendanceHTTPRequest(
		t,
		stdhttp.MethodPut,
		`{"records":[{"student_id":"`+httpAttendanceStudentID+`","status":"absent"}]}`,
	)
	handler(response, request)

	if response.Code != stdhttp.StatusNoContent ||
		service.date != "2026-11-12" ||
		len(service.saved) != 1 ||
		service.saved[0].Status != "absent" {
		t.Fatalf("enregistrement inattendu: statut=%d date=%q records=%+v body=%s",
			response.Code, service.date, service.saved, response.Body.String())
	}
}

func TestTeacherClassAttendanceHTTPRejectsInvalidBodyAndMissingSession(t *testing.T) {
	handler, err := NewTeacherClassAttendanceHandler(&teacherClassAttendanceStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	invalid := httptest.NewRecorder()
	handler(invalid, newTeacherClassAttendanceHTTPRequest(t, stdhttp.MethodPut, `{"records":[],"other":true}`))
	if invalid.Code != stdhttp.StatusBadRequest {
		t.Fatalf("corps invalide: statut=%d", invalid.Code)
	}

	request := httptest.NewRequest(stdhttp.MethodGet,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/attendance/2026-11-12", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	routeContext.URLParams.Add("date", "2026-11-12")
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	unauthorized := httptest.NewRecorder()
	handler(unauthorized, request)
	if unauthorized.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("session absente: statut=%d", unauthorized.Code)
	}
}

func newTeacherClassAttendanceHTTPRequest(t *testing.T, method, body string) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		method,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/attendance/2026-11-12",
		strings.NewReader(body),
	)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	routeContext.URLParams.Add("date", "2026-11-12")
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}

var _ teacherClassAttendanceService = (*teacherClassAttendanceStub)(nil)
