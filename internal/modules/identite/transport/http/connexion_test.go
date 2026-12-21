package http

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type loginCodeStub struct {
	contact string
	err     error
	calls   int
}

func (s *loginCodeStub) Execute(_ context.Context, contact string) error {
	s.calls++
	s.contact = contact
	return s.err
}

type loginStub struct {
	contact string
	code    string
	result  application.LoginResult
	err     error
	calls   int
}

func (s *loginStub) Execute(_ context.Context, contact, code string) (application.LoginResult, error) {
	s.calls++
	s.contact = contact
	s.code = code
	return s.result, s.err
}

type teacherCodeLoginStub struct {
	contact string
	code    string
	result  application.LoginResult
	err     error
	calls   int
}

func (s *teacherCodeLoginStub) Execute(
	_ context.Context,
	contact string,
	code string,
) (application.LoginResult, error) {
	s.calls++
	s.contact = contact
	s.code = code
	return s.result, s.err
}

func loginRequestFor(t *testing.T, target, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func loginLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&strings.Builder{}, nil))
}

func TestLoginCodeHTTPAcceptsAContact(t *testing.T) {
	service := &loginCodeStub{}
	handler, err := NewLoginCodeHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginRequestFor(t, "/api/v1/sessions/code", `{"contact":"060000004"}`))

	if response.Code != http.StatusAccepted || service.calls != 1 {
		t.Fatalf("statut=%d appels=%d", response.Code, service.calls)
	}
	if service.contact != "060000004" {
		t.Fatalf("contact reçu = %q", service.contact)
	}
	if !strings.Contains(response.Body.String(), `"expires_in":300`) ||
		!strings.Contains(response.Body.String(), `"delivery_status":"not_confirmed"`) {
		t.Fatalf("corps = %s", response.Body.String())
	}
}

func TestLoginCodeHTTPAcceptsPhoneField(t *testing.T) {
	service := &loginCodeStub{}
	handler, err := NewLoginCodeHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginRequestFor(t, "/api/v1/auth/otp/send", `{"phone":"+242069611047"}`))
	if response.Code != http.StatusAccepted || service.contact != "+242069611047" {
		t.Fatalf("statut=%d contact=%q corps=%s", response.Code, service.contact, response.Body.String())
	}
}

func TestTeacherCodeLoginHTTPAcceptsContactAndCode(t *testing.T) {
	service := &teacherCodeLoginStub{
		result: application.LoginResult{
			AccessToken: "teacher-session",
			User: application.LoginUser{
				ID: "a1b2c3d4-e5f6-4711-8910-111213141516",
			},
		},
	}

	handler, err := NewTeacherCodeLoginHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginRequestFor(
		t,
		"/api/v1/sessions/teacher",
		`{"contact":"prof@example.test","code":"EW9S-N2CD"}`,
	))

	if response.Code != http.StatusCreated ||
		service.calls != 1 ||
		service.contact != "prof@example.test" ||
		service.code != "EW9S-N2CD" {
		t.Fatalf("statut=%d appels=%d contact=%q code=%q corps=%s",
			response.Code, service.calls, service.contact, service.code, response.Body.String())
	}
}

func TestTeacherCodeLoginHTTPMapsContactAndCodeErrors(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"contact inconnu", application.ErrTeacherContactNotFound, http.StatusNotFound, "teacher_contact_not_found"},
		{"code incorrect", application.ErrInvalidLoginCode, http.StatusUnauthorized, "invalid_teacher_code"},
		{"code expiré", application.ErrLoginCodeExpired, http.StatusUnauthorized, "invalid_teacher_code"},
		{"code déjà utilisé", application.ErrLoginCodeNotFound, http.StatusUnauthorized, "invalid_teacher_code"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &teacherCodeLoginStub{err: test.err}
			handler, err := NewTeacherCodeLoginHandler(service, loginLogger())
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, loginRequestFor(
				t,
				"/api/v1/sessions/teacher",
				`{"contact":"prof@example.test","code":"EW9S-N2CD"}`,
			))
			if response.Code != test.status ||
				!strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("statut=%d corps=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestTeacherCodeLoginHTTPRejectsUnknownFields(t *testing.T) {
	service := &teacherCodeLoginStub{}
	handler, err := NewTeacherCodeLoginHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginRequestFor(
		t,
		"/api/v1/sessions/teacher",
		`{"contact":"prof@example.test","code":"EW9S-N2CD","admin":true}`,
	))
	if response.Code != http.StatusBadRequest || service.calls != 0 {
		t.Fatalf("statut=%d appels=%d corps=%s", response.Code, service.calls, response.Body.String())
	}
}

func TestLoginCodeHTTPMapsDeliveryAndInput(t *testing.T) {
	for _, test := range []struct {
		name   string
		body   string
		err    error
		status int
		code   string
	}{
		{"livraison absente", `{"contact":"060000004"}`, application.ErrLoginCodeDelivery, http.StatusServiceUnavailable, "login_code_unavailable"},
		{"limite de demandes", `{"contact":"060000004"}`, application.ErrLoginCodeRateLimited, http.StatusTooManyRequests, "otp_rate_limited"},
		{"contact invalide", `{"contact":"x"}`, application.ErrInvalidLoginContact, http.StatusBadRequest, "invalid_request"},
		{"champ en trop", `{"contact":"060000004","role":"admin"}`, nil, http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &loginCodeStub{err: test.err}
			handler, err := NewLoginCodeHandler(service, loginLogger())
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, loginRequestFor(t, "/api/v1/sessions/code", test.body))
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("statut=%d corps=%s", response.Code, response.Body.String())
			}
		})
	}
	service := &loginCodeStub{}
	handler, err := NewLoginCodeHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginRequestFor(t, "/api/v1/auth/otp/send",
		`{"contact":"060000004","phone":"+242069611047"}`))
	if response.Code != http.StatusBadRequest || service.calls != 0 {
		t.Fatalf("contact conflict statut=%d appels=%d corps=%s", response.Code, service.calls, response.Body.String())
	}
}

func TestLoginHTTPReturnsASession(t *testing.T) {
	expires := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	service := &loginStub{
		result: application.LoginResult{
			AccessToken: "jeton-secret",
			ExpiresAt:   expires,
			User: application.LoginUser{
				ID:         "a1b2c3d4-e5f6-4711-8910-111213141516",
				FirstName:  "Christian",
				LastName:   "Tsimba",
				Phone:      "+242060000004",
				Roles:      []string{"teacher"},
				SchoolID:   "b1b2c3d4-e5f6-4711-8910-111213141516",
				SchoolName: "Établissement de démonstration",
			},
		},
	}
	handler, err := NewLoginHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginRequestFor(
		t,
		"/api/v1/sessions",
		`{"contact":"060000004","code":"123456"}`,
	))

	if response.Code != http.StatusCreated {
		t.Fatalf("statut = %d %s", response.Code, response.Body.String())
	}
	if service.contact != "060000004" || service.code != "123456" {
		t.Fatalf("requête reçue = %q %q", service.contact, service.code)
	}
	for _, champ := range []string{
		`"access_token":"jeton-secret"`,
		`"token_type":"Bearer"`,
		`"first_name":"Christian"`,
		`"roles":["teacher"]`,
		`"school":{"id":"b1b2c3d4-e5f6-4711-8910-111213141516","name":"Établissement de démonstration"}`,
	} {
		if !strings.Contains(response.Body.String(), champ) {
			t.Fatalf("champ %s absent: %s", champ, response.Body.String())
		}
	}
}

func TestLoginHTTPMapsErrors(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"code inconnu", application.ErrLoginCodeNotFound, http.StatusUnauthorized, "invalid_code"},
		{"code faux", application.ErrInvalidLoginCode, http.StatusUnauthorized, "invalid_code"},
		{"code expiré", application.ErrLoginCodeExpired, http.StatusGone, "code_expired"},
		{"trop d'essais", application.ErrLoginCodeTooManyTries, http.StatusTooManyRequests, "too_many_attempts"},
		{"contact invalide", application.ErrInvalidLoginContact, http.StatusBadRequest, "invalid_request"},
		{"livraison absente", application.ErrLoginCodeDelivery, http.StatusServiceUnavailable, "login_code_unavailable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &loginStub{err: test.err}
			handler, err := NewLoginHandler(service, loginLogger())
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, loginRequestFor(
				t,
				"/api/v1/auth/otp/verify",
				`{"phone":"060000004","code":"123456"}`,
			))
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("statut=%d corps=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestLoginHTTPRejectsNonJSON(t *testing.T) {
	service := &loginStub{}
	handler, err := NewLoginHandler(service, loginLogger())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "text/plain")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnsupportedMediaType || service.calls != 0 {
		t.Fatalf("statut=%d appels=%d", response.Code, service.calls)
	}
}
