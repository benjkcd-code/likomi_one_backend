package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherAccountCreatorStub struct {
	account      application.TeacherAccount
	registration application.TeacherRegistration
	err          error
	calls        int
}

func (s *teacherAccountCreatorStub) Execute(_ context.Context, registration application.TeacherRegistration) (application.TeacherAccount, error) {
	s.calls++
	s.registration = registration
	return s.account, s.err
}

func TestCreateTeacherAccountHTTPCreatesOnlyWithTeacherCode(t *testing.T) {
	service := &teacherAccountCreatorStub{account: application.TeacherAccount{
		UserID:      domaine.UserID("a1b2c3d4-e5f6-4711-8910-111213141516"),
		SchoolID:    "b1b2c3d4-e5f6-4711-8910-111213141516",
		SchoolName:  "Établissement test",
		CreatedAt:   time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC),
		AccessToken: "test-access-token",
		ExpiresAt:   time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
	}}
	handler, err := NewTeacherAccountHandler(service, slog.New(slog.NewTextHandler(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts/teachers", strings.NewReader(
		`{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true,"teacher_code":"ABCD-EFGH"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated ||
		!strings.Contains(response.Body.String(), `"role":"teacher"`) ||
		!strings.Contains(response.Body.String(), `"token_type":"Bearer"`) ||
		!strings.Contains(response.Body.String(), `"access_token":"test-access-token"`) ||
		!strings.Contains(response.Body.String(), `"school_name":"Établissement test"`) ||
		!strings.Contains(response.Body.String(), service.account.SchoolID) {
		t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
	}
	if service.calls != 1 || service.registration.TeacherCode != "ABCD-EFGH" {
		t.Fatalf("code professeur non transmis: %+v", service.registration)
	}
}

func TestCreateTeacherAccountHTTPRejectsInvalidCodeAndClientRole(t *testing.T) {
	for _, test := range []struct {
		name   string
		body   string
		err    error
		status int
		code   string
	}{
		{
			name: "code inconnu",
			body: `{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true,"teacher_code":"ABCD-EFGH"}`,
			err:  application.ErrInvalidTeacherCode, status: stdhttp.StatusUnprocessableEntity,
			code: "teacher_code_invalid",
		},
		{
			name:   "rôle fourni par le client",
			body:   `{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true,"teacher_code":"ABCD-EFGH","role":"teacher"}`,
			status: stdhttp.StatusBadRequest, code: "invalid_request",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &teacherAccountCreatorStub{err: test.err}
			handler, err := NewTeacherAccountHandler(service, nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts/teachers", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
			}
			if test.err == nil && service.calls != 0 {
				t.Fatal("un rôle fourni par le client ne doit jamais parvenir au cas d'usage")
			}
		})
	}
}

func TestCreateTeacherAccountHTTPDoesNotExposeCodeOnError(t *testing.T) {
	const code = "ABCD-EFGH"
	service := &teacherAccountCreatorStub{err: errors.New("internal error with " + code)}
	handler, err := NewTeacherAccountHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts/teachers", strings.NewReader(
		`{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true,"teacher_code":"`+code+`"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != stdhttp.StatusInternalServerError || strings.Contains(response.Body.String(), code) {
		t.Fatalf("le code ne doit pas être exposé: %d %s", response.Code, response.Body.String())
	}
}
