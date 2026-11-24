package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type adminSchoolsStub struct {
	schools []application.AdminSchool
	err     error
}

func (s *adminSchoolsStub) Execute(context.Context) ([]application.AdminSchool, error) {
	return s.schools, s.err
}

type adminTeachersStub struct {
	teachers []application.AdminTeacher
	err      error
}

func (s *adminTeachersStub) Execute(context.Context) ([]application.AdminTeacher, error) {
	return s.teachers, s.err
}

type adminRegistrationGeneratorStub struct {
	generated application.AdminGeneratedCode
	err       error
	schoolID  string
	days      int
}

func (s *adminRegistrationGeneratorStub) Execute(
	_ context.Context,
	schoolID string,
	days int,
) (application.AdminGeneratedCode, error) {
	s.schoolID = schoolID
	s.days = days
	return s.generated, s.err
}

type adminLoginGeneratorStub struct {
	generated application.AdminGeneratedCode
	err       error
	contact   string
	userID    string
	days      int
}

func (s *adminLoginGeneratorStub) Execute(
	_ context.Context,
	contact string,
	userID string,
	days int,
) (application.AdminGeneratedCode, error) {
	s.contact = contact
	s.userID = userID
	s.days = days
	return s.generated, s.err
}

func adminTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&strings.Builder{}, nil))
}

func TestAdminSchoolsHandler(t *testing.T) {
	handler, err := NewAdminSchoolsHandler(&adminSchoolsStub{schools: []application.AdminSchool{
		{ID: "b1b2c3d4-e5f6-4711-8910-111213141516", Name: "École test"},
	}}, adminTestLogger())
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/admin/schools", nil))

	if response.Code != 200 {
		t.Fatalf("statut attendu 200, reçu %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"name":"École test"`) {
		t.Fatalf("corps inattendu: %s", response.Body.String())
	}
}

func TestAdminTeachersHandler(t *testing.T) {
	handler, err := NewAdminTeachersHandler(&adminTeachersStub{teachers: []application.AdminTeacher{
		{ID: "2e92646b-971f-4fc8-ac13-ab081f681634", FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001"},
	}}, adminTestLogger())
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/admin/teachers", nil))

	if response.Code != 200 {
		t.Fatalf("statut attendu 200, reçu %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"last_name":"Lovelace"`) {
		t.Fatalf("corps inattendu: %s", response.Body.String())
	}
}

func TestAdminTeacherRegistrationCodeHandler(t *testing.T) {
	service := &adminRegistrationGeneratorStub{generated: application.AdminGeneratedCode{
		Code:      "ABCD-EFGH",
		ExpiresAt: time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC),
		School:    &application.AdminSchool{ID: "b1b2c3d4-e5f6-4711-8910-111213141516", Name: "École test"},
	}}
	handler, err := NewAdminTeacherRegistrationCodeHandler(service, adminTestLogger())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/api/v1/admin/teacher-codes", strings.NewReader(
		`{"school_id":"b1b2c3d4-e5f6-4711-8910-111213141516","valid_for_days":90}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 201 {
		t.Fatalf("statut attendu 201, reçu %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"code":"ABCD-EFGH"`) {
		t.Fatalf("corps inattendu: %s", response.Body.String())
	}
	if service.days != 90 || service.schoolID != "b1b2c3d4-e5f6-4711-8910-111213141516" {
		t.Fatalf("entrée inattendue: %+v", service)
	}
}

func TestAdminTeacherRegistrationCodeHandlerErreurs(t *testing.T) {
	cas := []struct {
		nom    string
		err    error
		statut int
		code   string
	}{
		{nom: "requête invalide", err: application.ErrInvalidAdminCodeRequest, statut: 400, code: "invalid_request"},
		{nom: "établissement inconnu", err: application.ErrAdminSchoolNotFound, statut: 404, code: "school_not_found"},
	}
	for _, test := range cas {
		t.Run(test.nom, func(t *testing.T) {
			handler, err := NewAdminTeacherRegistrationCodeHandler(
				&adminRegistrationGeneratorStub{err: test.err},
				adminTestLogger(),
			)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("POST", "/api/v1/admin/teacher-codes", strings.NewReader(`{"school_id":"x"}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.statut {
				t.Fatalf("statut attendu %d, reçu %d", test.statut, response.Code)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["error"] != test.code {
				t.Fatalf("code attendu %q, reçu %q", test.code, body["error"])
			}
		})
	}
}

func TestAdminTeacherLoginCodeHandler(t *testing.T) {
	service := &adminLoginGeneratorStub{generated: application.AdminGeneratedCode{
		Code:      "EFGH-JKLM",
		ExpiresAt: time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC),
		Teacher:   &application.AdminTeacher{ID: "2e92646b-971f-4fc8-ac13-ab081f681634", FirstName: "Ada", LastName: "Lovelace"},
	}}
	handler, err := NewAdminTeacherLoginCodeHandler(service, adminTestLogger())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/api/v1/admin/teacher-login-codes", strings.NewReader(
		`{"contact":"057084427","valid_for_days":30}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 201 {
		t.Fatalf("statut attendu 201, reçu %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"code":"EFGH-JKLM"`) {
		t.Fatalf("corps inattendu: %s", response.Body.String())
	}
	if service.contact != "057084427" || service.days != 30 {
		t.Fatalf("entrée inattendue: %+v", service)
	}
}

func TestAdminTeacherLoginCodeHandlerErreurs(t *testing.T) {
	cas := []struct {
		nom    string
		err    error
		statut int
		code   string
	}{
		{nom: "professeur inconnu", err: application.ErrAdminTeacherNotFound, statut: 404, code: "teacher_not_found"},
		{nom: "rôle manquant", err: application.ErrAdminTeacherRoleRequired, statut: 422, code: "teacher_role_required"},
	}
	for _, test := range cas {
		t.Run(test.nom, func(t *testing.T) {
			handler, err := NewAdminTeacherLoginCodeHandler(
				&adminLoginGeneratorStub{err: test.err},
				adminTestLogger(),
			)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("POST", "/api/v1/admin/teacher-login-codes", strings.NewReader(`{"contact":"x"}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.statut {
				t.Fatalf("statut attendu %d, reçu %d", test.statut, response.Code)
			}
			if !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("code %q attendu dans %s", test.code, response.Body.String())
			}
		})
	}
}

func TestAdminHandlersRefusentMauvaisContentType(t *testing.T) {
	handler, err := NewAdminTeacherLoginCodeHandler(
		&adminLoginGeneratorStub{},
		adminTestLogger(),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/v1/admin/teacher-login-codes", strings.NewReader(`{}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 415 {
		t.Fatalf("statut attendu 415, reçu %d", response.Code)
	}
}
