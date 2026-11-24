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

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const httpTestSecret = "sensitive-session-secret"

type authenticatorStub struct {
	principal application.Principal
	err       error
	secret    string
}

type testSessionRepository struct{ session domaine.Session }

func (s testSessionRepository) FindSessionByTokenHash(context.Context, string) (domaine.Session, error) {
	return s.session, nil
}

func (testSessionRepository) ListSessions(context.Context, domaine.UserID) ([]domaine.Session, error) {
	return nil, nil
}

func (testSessionRepository) RevokeSession(context.Context, domaine.SessionID, domaine.UserID) error {
	return nil
}

type testUserReader struct{ user domaine.User }

func (r testUserReader) ReadUser(context.Context, domaine.UserID) (domaine.User, error) {
	return r.user, nil
}

type testRoleRepository struct{ roles []domaine.Role }

func (r testRoleRepository) ListRoles(context.Context, domaine.UserID) ([]domaine.Role, error) {
	return r.roles, nil
}

func (testRoleRepository) AssignRole(context.Context, domaine.UserID, domaine.Role) error {
	return nil
}

type testClock struct{ now time.Time }

func (c testClock) Maintenant() time.Time { return c.now }

func (s *authenticatorStub) AuthenticateSession(_ context.Context, secret string) (application.Principal, error) {
	s.secret = secret
	return s.principal, s.err
}

func TestRequireSessionRejectsMissingCredential(t *testing.T) {
	authenticator := &authenticatorStub{}
	handler := protectedHandler(t, authenticator, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(stdhttp.MethodGet, "/", nil))

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut = %d, attendu 401", response.Code)
	}
	if !strings.Contains(response.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatal("le challenge Bearer doit être présent")
	}
	if authenticator.secret != "" {
		t.Fatal("un appel sans session ne doit pas appeler le validateur")
	}
}

func TestPrincipalFromContextRejectsMissingPrincipal(t *testing.T) {
	if _, ok := PrincipalFromContext(context.Background()); ok {
		t.Fatal("un contexte non authentifié ne doit pas contenir de principal")
	}
}

func TestRequireSessionInjectsAuthenticatedPrincipal(t *testing.T) {
	expected := validTestPrincipal(t)
	authenticator := &authenticatorStub{principal: expected}
	handler := protectedHandler(t, authenticator, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	request := httptest.NewRequest(stdhttp.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+httpTestSecret)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut = %d, attendu 200", response.Code)
	}
	if authenticator.secret != httpTestSecret {
		t.Fatal("le middleware doit transmettre le credential au validateur sans l'enregistrer")
	}
	if !strings.Contains(response.Body.String(), expected.UserID().String()) {
		t.Fatalf("le handler n'a pas reçu le principal: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), httpTestSecret) {
		t.Fatal("le secret ne doit jamais apparaître dans la réponse")
	}
}

func TestRequireSessionRejectsInvalidPrincipalFromAuthenticator(t *testing.T) {
	authenticator := &authenticatorStub{}
	handler := protectedHandler(t, authenticator, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	request := httptest.NewRequest(stdhttp.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+httpTestSecret)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut = %d, attendu 401", response.Code)
	}
}

func TestRequireSessionHidesInvalidCredentialAndDependencyErrors(t *testing.T) {
	for _, test := range []struct {
		name       string
		err        error
		status     int
		errorCode  string
		logMustNot string
	}{
		{
			name:      "secret invalide",
			err:       application.ErrUnauthenticated,
			status:    stdhttp.StatusUnauthorized,
			errorCode: `"error":"unauthorized"`,
		},
		{
			name:       "dépendance indisponible",
			err:        errors.New("échec interne associé à " + httpTestSecret),
			status:     stdhttp.StatusServiceUnavailable,
			errorCode:  `"error":"authentication_unavailable"`,
			logMustNot: httpTestSecret,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			authenticator := &authenticatorStub{err: test.err}
			handler := protectedHandler(t, authenticator, slog.New(slog.NewTextHandler(&logs, nil)))
			request := httptest.NewRequest(stdhttp.MethodGet, "/", nil)
			request.Header.Set("Authorization", "Bearer "+httpTestSecret)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.status)
			}
			if !strings.Contains(response.Body.String(), test.errorCode) {
				t.Fatalf("réponse inattendue: %s", response.Body.String())
			}
			if strings.Contains(response.Body.String(), httpTestSecret) {
				t.Fatal("le secret ne doit pas apparaître dans la réponse d'erreur")
			}
			if test.logMustNot != "" && strings.Contains(logs.String(), test.logMustNot) {
				t.Fatal("le secret ne doit pas apparaître dans les journaux")
			}
		})
	}
}

func TestRequireSessionRejectsDuplicateAuthorizationHeaders(t *testing.T) {
	authenticator := &authenticatorStub{}
	handler := protectedHandler(t, authenticator, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	request := httptest.NewRequest(stdhttp.MethodGet, "/", nil)
	request.Header.Add("Authorization", "Bearer first")
	request.Header.Add("Authorization", "Bearer second")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut = %d, attendu 401", response.Code)
	}
	if authenticator.secret != "" {
		t.Fatal("les en-têtes Authorization dupliqués doivent être rejetés avant validation")
	}
}

func protectedHandler(t *testing.T, authenticator application.SessionAuthenticator, logger *slog.Logger) stdhttp.Handler {
	t.Helper()
	middleware, err := RequireSession(authenticator, logger)
	if err != nil {
		t.Fatalf("RequireSession() erreur inattendue: %v", err)
	}
	return middleware(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			stdhttp.Error(w, "principal absent", stdhttp.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(principal.UserID().String()))
	}))
}

func validTestPrincipal(t *testing.T) application.Principal {
	t.Helper()
	now := time.Now().UTC()
	userID := domaine.UserID("a1b2c3d4-e5f6-4711-8910-111213141516")
	sessions := testSessionRepository{session: domaine.Session{
		ID:        domaine.SessionID("b1b2c3d4-e5f6-4711-8910-111213141516"),
		UserID:    userID,
		ExpiresAt: now.Add(time.Hour),
	}}
	users := testUserReader{user: domaine.User{ID: userID}}
	roles := testRoleRepository{roles: []domaine.Role{domaine.RoleStudent}}
	authenticator, err := application.NewAuthenticateSession(sessions, users, roles, testClock{now})
	if err != nil {
		t.Fatalf("NewAuthenticateSession() erreur inattendue: %v", err)
	}
	principal, err := authenticator.AuthenticateSession(context.Background(), httpTestSecret)
	if err != nil {
		t.Fatalf("AuthenticateSession() erreur inattendue: %v", err)
	}
	return principal
}
