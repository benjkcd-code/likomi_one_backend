package http

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentAccountCreatorStub struct {
	account      application.StudentAccount
	err          error
	registration application.StudentRegistration
	calls        int
}

func (s *studentAccountCreatorStub) Execute(_ context.Context, registration application.StudentRegistration) (application.StudentAccount, error) {
	s.calls++
	s.registration = registration
	return s.account, s.err
}

func TestCreateStudentAccountHTTPReturnsCreatedWithoutAcceptingRoleOrCode(t *testing.T) {
	service := &studentAccountCreatorStub{
		account: application.StudentAccount{
			UserID:      domaine.UserID("a1b2c3d4-e5f6-4711-8910-111213141516"),
			CreatedAt:   time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC),
			AccessToken: "test-student-session",
			ExpiresAt:   time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		},
	}
	handler, err := NewStudentAccountHandler(service, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts", strings.NewReader(
		`{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","email":"","gender":"female","birth_date":"2000-12-10","terms_accepted":true}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut = %d, attendu 201: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), service.account.UserID.String()) {
		t.Fatalf("identifiant du compte absent: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"access_token":"test-student-session"`) ||
		!strings.Contains(response.Body.String(), `"token_type":"Bearer"`) ||
		!strings.Contains(response.Body.String(), `"expires_at":"2026-11-19T00:00:00Z"`) {
		t.Fatalf("session élève absente de la réponse: %s", response.Body.String())
	}
	if service.calls != 1 || service.registration.Phone != "+242060000001" ||
		service.registration.Gender != "female" || !service.registration.TermsAccepted {
		t.Fatalf("inscription transmise incorrectement: %+v", service.registration)
	}
}

func TestCreateStudentAccountHTTPRejectsMalformedRequests(t *testing.T) {
	for _, test := range []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "type de contenu absent", body: `{}`},
		{name: "JSON invalide", contentType: "application/json", body: `{`},
		{name: "date invalide", contentType: "application/json", body: `{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"10-12-2000","terms_accepted":true}`},
		{name: "rôle fourni par le client", contentType: "application/json", body: `{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true,"role":"teacher"}`},
		{name: "code fourni à l'inscription", contentType: "application/json", body: `{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true,"invitation_code":"ABC123"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &studentAccountCreatorStub{}
			handler, err := NewStudentAccountHandler(service, nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts", strings.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code < 400 || response.Code >= 500 {
				t.Fatalf("statut inattendu: %d body=%s", response.Code, response.Body.String())
			}
			if service.calls != 0 {
				t.Fatal("la requête invalide ne doit pas appeler le cas d'usage")
			}
		})
	}
}

func TestCreateStudentAccountHTTPHidesConflictsAndTechnicalErrors(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "coordonnée déjà utilisée", err: application.ErrAccountContactConflict, status: stdhttp.StatusConflict, code: "contact_unavailable"},
		{name: "erreur technique sensible", err: errors.New("db failure for ada@example.test"), status: stdhttp.StatusInternalServerError, code: "account_creation_failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			service := &studentAccountCreatorStub{err: test.err}
			handler, err := NewStudentAccountHandler(service, slog.New(slog.NewTextHandler(&logs, nil)))
			if err != nil {
				t.Fatal(err)
			}

			request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts", strings.NewReader(
				`{"first_name":"Ada","last_name":"Lovelace","email":"ada@example.test","birth_date":"2000-12-10","terms_accepted":true}`,
			))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("statut/réponse inattendus: %d %s", response.Code, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "ada@example.test") || strings.Contains(logs.String(), "ada@example.test") {
				t.Fatal("la coordonnée ne doit apparaître ni dans la réponse ni dans les journaux")
			}
		})
	}
}

func TestCreateStudentAccountHTTPLogsSafePostgresDiagnostics(t *testing.T) {
	const privateDetail = "Key (phone)=(+242060000001) already exists"
	var logs bytes.Buffer
	service := &studentAccountCreatorStub{err: &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "users_phone_unique",
		TableName:      "users",
		ColumnName:     "phone",
		Detail:         privateDetail,
	}}
	handler, err := NewStudentAccountHandler(service, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/accounts", strings.NewReader(
		`{"first_name":"Ada","last_name":"Lovelace","phone":"+242060000001","birth_date":"2000-12-10","terms_accepted":true}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusInternalServerError {
		t.Fatalf("statut = %d, attendu 500", response.Code)
	}
	if !strings.Contains(logs.String(), "23505") || !strings.Contains(logs.String(), "users_phone_unique") {
		t.Fatalf("diagnostic SQL non journalisé: %s", logs.String())
	}
	if strings.Contains(logs.String(), privateDetail) || strings.Contains(logs.String(), "+242060000001") {
		t.Fatal("les détails de la contrainte et les coordonnées ne doivent pas apparaître dans les journaux")
	}
}
