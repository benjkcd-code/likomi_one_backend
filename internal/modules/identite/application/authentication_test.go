package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	testSecret                  = "test-only-random-session-secret"
	testAuthenticationUserID    = "a1b2c3d4-e5f6-4711-8910-111213141516"
	testAuthenticationSessionID = "b1b2c3d4-e5f6-4711-8910-111213141516"
)

type testClock struct{ now time.Time }

func (c testClock) Maintenant() time.Time { return c.now }

type sessionReaderStub struct {
	session          domaine.Session
	err              error
	hash             string
	revokedSessionID domaine.SessionID
	revokedUserID    domaine.UserID
	revokeErr        error
}

func (s *sessionReaderStub) FindSessionByTokenHash(_ context.Context, hash string) (domaine.Session, error) {
	s.hash = hash
	return s.session, s.err
}

func (*sessionReaderStub) ListSessions(context.Context, domaine.UserID) ([]domaine.Session, error) {
	return nil, nil
}

func (s *sessionReaderStub) RevokeSession(_ context.Context, sessionID domaine.SessionID, userID domaine.UserID) error {
	s.revokedSessionID = sessionID
	s.revokedUserID = userID
	return s.revokeErr
}

type userReaderStub struct {
	user  domaine.User
	err   error
	calls int
}

func (s *userReaderStub) ReadUser(context.Context, domaine.UserID) (domaine.User, error) {
	s.calls++
	return s.user, s.err
}

type roleRepositoryStub struct {
	roles []domaine.Role
	err   error
	calls int
}

func (s *roleRepositoryStub) ListRoles(context.Context, domaine.UserID) ([]domaine.Role, error) {
	s.calls++
	return s.roles, s.err
}

func (*roleRepositoryStub) AssignRole(context.Context, domaine.UserID, domaine.Role) error {
	return nil
}

func TestAuthenticateSessionReturnsPrincipalForActiveSession(t *testing.T) {
	now := time.Date(2026, time.November, 12, 12, 0, 0, 0, time.UTC)
	sessions, users, roles := validAuthenticationDependencies(now)
	roles.roles = []domaine.Role{domaine.RoleStudent, domaine.RoleParent}
	authenticator := newTestAuthenticator(t, sessions, users, roles, testClock{now})

	principal, err := authenticator.AuthenticateSession(context.Background(), testSecret)
	if err != nil {
		t.Fatalf("AuthenticateSession() erreur inattendue: %v", err)
	}
	if principal.UserID().String() != testAuthenticationUserID || principal.SessionID().String() != testAuthenticationSessionID {
		t.Fatalf("principal inattendu: %+v", principal)
	}
	if !principal.HasRole(domaine.RoleStudent) || principal.HasRole(domaine.RoleTeacher) {
		t.Fatalf("rôles inattendus: %v", principal.Roles())
	}

	digest := sha256.Sum256([]byte(testSecret))
	if sessions.hash != hex.EncodeToString(digest[:]) {
		t.Fatal("le secret brut doit être remplacé par son empreinte SHA-256 avant la recherche")
	}
}

func TestPrincipalBuildsAuthorizationSubjectFromValidatedIdentity(t *testing.T) {
	principal := Principal{
		userID:    testUserIDValue(),
		sessionID: testSessionIDValue(),
		roles:     []domaine.Role{domaine.RoleParent, domaine.RoleStudent},
	}
	if !principal.IsAuthenticated() {
		t.Fatal("le principal de test devrait être valide")
	}

	subject, err := principal.AuthorizationSubject()
	if err != nil {
		t.Fatalf("AuthorizationSubject() erreur inattendue: %v", err)
	}
	if subject.ID != testAuthenticationUserID || len(subject.Roles) != 2 ||
		subject.Roles[0] != "parent" || subject.Roles[1] != "student" {
		t.Fatalf("sujet d'autorisation inattendu: %+v", subject)
	}
	if _, err := (Principal{}).AuthorizationSubject(); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("principal invalide: erreur=%v, attendu ErrUnauthenticated", err)
	}
}

func TestAuthenticateSessionRejectsExpiredAndRevokedSessions(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name    string
		session domaine.Session
	}{
		{
			name: "expirée",
			session: domaine.Session{
				ID: testSessionIDValue(), UserID: testUserIDValue(), ExpiresAt: now,
			},
		},
		{
			name: "révoquée",
			session: func() domaine.Session {
				revokedAt := now.Add(-time.Minute)
				return domaine.Session{
					ID: testSessionIDValue(), UserID: testUserIDValue(),
					ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt,
				}
			}(),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sessions, users, roles := validAuthenticationDependencies(now)
			sessions.session = test.session
			authenticator := newTestAuthenticator(t, sessions, users, roles, testClock{now})
			if _, err := authenticator.AuthenticateSession(context.Background(), testSecret); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("erreur = %v, attendu ErrUnauthenticated", err)
			}
			if users.calls != 0 || roles.calls != 0 {
				t.Fatal("une session inactive ne doit pas charger l'utilisateur ni ses rôles")
			}
		})
	}
}

func TestAuthenticateSessionRejectsUnknownSecret(t *testing.T) {
	now := time.Now().UTC()
	sessions, users, roles := validAuthenticationDependencies(now)
	sessions.err = domaine.ErrSessionNotFound
	authenticator := newTestAuthenticator(t, sessions, users, roles, testClock{now})

	_, err := authenticator.AuthenticateSession(context.Background(), testSecret)
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("erreur = %v, attendu ErrUnauthenticated", err)
	}
	if users.calls != 0 {
		t.Fatal("un secret inconnu ne doit pas consulter d'utilisateur")
	}
}

func TestAuthenticateSessionRejectsMissingOrDeletedUser(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name string
		user domaine.User
		err  error
	}{
		{name: "absent", err: domaine.ErrUserNotFound},
		{
			name: "supprimé",
			user: func() domaine.User {
				deletedAt := now.Add(-time.Hour)
				return domaine.User{ID: testUserIDValue(), DeletedAt: &deletedAt}
			}(),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sessions, users, roles := validAuthenticationDependencies(now)
			users.user, users.err = test.user, test.err
			authenticator := newTestAuthenticator(t, sessions, users, roles, testClock{now})
			if _, err := authenticator.AuthenticateSession(context.Background(), testSecret); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("erreur = %v, attendu ErrUnauthenticated", err)
			}
			if roles.calls != 0 {
				t.Fatal("les rôles ne doivent pas être lus pour un utilisateur absent ou supprimé")
			}
		})
	}
}

func TestAuthenticateSessionPropagatesRepositoryFailures(t *testing.T) {
	now := time.Now().UTC()
	databaseFailure := errors.New("database unavailable")
	sessions, users, roles := validAuthenticationDependencies(now)
	users.err = databaseFailure
	authenticator := newTestAuthenticator(t, sessions, users, roles, testClock{now})

	_, err := authenticator.AuthenticateSession(context.Background(), testSecret)
	if !errors.Is(err, databaseFailure) {
		t.Fatalf("erreur = %v, l'erreur de dépendance doit être conservée", err)
	}
}

func TestRevokeOwnSessionUsesAuthenticatedOwner(t *testing.T) {
	sessions := &sessionReaderStub{}
	revoker, err := NewRevokeOwnSession(sessions)
	if err != nil {
		t.Fatalf("NewRevokeOwnSession() erreur inattendue: %v", err)
	}
	principal := Principal{userID: testUserIDValue(), sessionID: testSessionIDValue()}
	targetSessionID := "c1b2c3d4-e5f6-4711-8910-111213141516"

	if err := revoker.Execute(context.Background(), principal, targetSessionID); err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if sessions.revokedUserID != principal.UserID() || sessions.revokedSessionID.String() != targetSessionID {
		t.Fatalf("la révocation n'a pas utilisé le propriétaire authentifié: user=%s session=%s", sessions.revokedUserID, sessions.revokedSessionID)
	}
}

func TestRevokeOwnSessionRejectsInvalidPrincipal(t *testing.T) {
	revoker, err := NewRevokeOwnSession(&sessionReaderStub{})
	if err != nil {
		t.Fatalf("NewRevokeOwnSession() erreur inattendue: %v", err)
	}

	if err := revoker.Execute(context.Background(), Principal{}, testAuthenticationSessionID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("erreur = %v, attendu ErrUnauthenticated", err)
	}
}

func TestRevokeOwnSessionPropagatesOwnershipDenial(t *testing.T) {
	sessions := &sessionReaderStub{revokeErr: domaine.ErrSessionNotFound}
	revoker, err := NewRevokeOwnSession(sessions)
	if err != nil {
		t.Fatalf("NewRevokeOwnSession() erreur inattendue: %v", err)
	}
	principal := Principal{userID: testUserIDValue(), sessionID: testSessionIDValue()}
	targetSessionID := "c1b2c3d4-e5f6-4711-8910-111213141516"

	if err := revoker.Execute(context.Background(), principal, targetSessionID); !errors.Is(err, domaine.ErrSessionNotFound) {
		t.Fatalf("erreur = %v, attendu ErrSessionNotFound pour une session d'un autre propriétaire", err)
	}
	if sessions.revokedUserID != principal.UserID() {
		t.Fatal("la révocation doit toujours être bornée à l'utilisateur authentifié")
	}
}

func validAuthenticationDependencies(now time.Time) (*sessionReaderStub, *userReaderStub, *roleRepositoryStub) {
	return &sessionReaderStub{
			session: domaine.Session{
				ID: testSessionIDValue(), UserID: testUserIDValue(), ExpiresAt: now.Add(time.Hour),
			},
		},
		&userReaderStub{user: domaine.User{ID: testUserIDValue()}},
		&roleRepositoryStub{}
}

func newTestAuthenticator(
	t *testing.T,
	sessions *sessionReaderStub,
	users *userReaderStub,
	roles *roleRepositoryStub,
	clock testClock,
) *AuthenticateSession {
	t.Helper()
	authenticator, err := NewAuthenticateSession(sessions, users, roles, clock)
	if err != nil {
		t.Fatalf("NewAuthenticateSession() erreur inattendue: %v", err)
	}
	return authenticator
}

func testUserIDValue() domaine.UserID { return domaine.UserID(testAuthenticationUserID) }

func testSessionIDValue() domaine.SessionID { return domaine.SessionID(testAuthenticationSessionID) }
