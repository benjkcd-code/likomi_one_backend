package identite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const parentID = "a1b2c3d4-e5f6-4711-8910-111213141516"
const childID = "b1b2c3d4-e5f6-4711-8910-111213141516"

type profileReaderStub struct{}

func (profileReaderStub) ReadProfile(context.Context, domaine.UserID) (domaine.User, error) {
	return domaine.User{}, nil
}

type profileAccessStub struct{}

func (profileAccessStub) AuthorizeProfileRead(context.Context, application.Principal, domaine.UserID) error {
	return nil
}

type childAccessStub struct {
	err       error
	calls     int
	principal application.Principal
	childID   domaine.UserID
}

func (s *childAccessStub) AuthorizeChildAccess(_ context.Context, principal application.Principal, childID domaine.UserID) error {
	s.calls++
	s.principal = principal
	s.childID = childID
	return s.err
}

type userReaderStub struct{ user domaine.User }

func (s userReaderStub) ReadUser(context.Context, domaine.UserID) (domaine.User, error) {
	return s.user, nil
}

type roleRepositoryStub struct{ roles []domaine.Role }

func (s roleRepositoryStub) ListRoles(context.Context, domaine.UserID) ([]domaine.Role, error) {
	return s.roles, nil
}

func (roleRepositoryStub) AssignRole(context.Context, domaine.UserID, domaine.Role) error {
	return nil
}

type sessionRepositoryStub struct{ session domaine.Session }

func (s sessionRepositoryStub) FindSessionByTokenHash(context.Context, string) (domaine.Session, error) {
	return s.session, nil
}

func (sessionRepositoryStub) ListSessions(context.Context, domaine.UserID) ([]domaine.Session, error) {
	return nil, nil
}

func (sessionRepositoryStub) RevokeSession(context.Context, domaine.SessionID, domaine.UserID) error {
	return nil
}

type testClock struct{ now time.Time }

func (c testClock) Maintenant() time.Time { return c.now }

func TestNewExposeUniquementLesContratsAutorises(t *testing.T) {
	denied := errors.New("accès enfant refusé")
	childAccess := &childAccessStub{err: denied}
	module, err := New(testDependencies(childAccess))
	if err != nil {
		t.Fatalf("New() erreur inattendue: %v", err)
	}

	principal := authenticatedPrincipal(t, parentID, domaine.RoleParent)
	if err := module.AuthorizeChildAccess(context.Background(), principal, childID); !errors.Is(err, denied) {
		t.Fatalf("erreur = %v, attendu %v", err, denied)
	}
	if childAccess.calls != 1 {
		t.Fatalf("vérifications d'accès = %d, attendu 1", childAccess.calls)
	}
	if childAccess.principal.UserID().String() != parentID || childAccess.childID.String() != childID {
		t.Fatalf("la politique enfant n'a pas reçu le principal authentifié et la cible: %+v, %s", childAccess.principal, childAccess.childID)
	}

	var _ application.ProfileService = module.Profiles()
	var _ ChildAccessAuthorizer = module
}

func TestModuleRefuseIdentifiantsParentEnfantInvalides(t *testing.T) {
	childAccess := &childAccessStub{}
	module, err := New(testDependencies(childAccess))
	if err != nil {
		t.Fatalf("New() erreur inattendue: %v", err)
	}

	if err := module.AuthorizeChildAccess(context.Background(), application.Principal{}, childID); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("erreur = %v, attendu ErrUnauthenticated", err)
	}
	if childAccess.calls != 0 {
		t.Fatal("le port a été appelé malgré un identifiant invalide")
	}
}

func testDependencies(childAccess application.ParentChildAccessAuthorizer) Dependencies {
	return Dependencies{
		Profiles:    profileReaderStub{},
		ProfileACL:  profileAccessStub{},
		ChildAccess: childAccess,
		Users:       userReaderStub{},
		Roles:       roleRepositoryStub{},
		Sessions:    sessionRepositoryStub{},
		Clock:       horloge.Systeme{},
	}
}

func authenticatedPrincipal(t *testing.T, userID string, role domaine.Role) application.Principal {
	t.Helper()
	now := time.Now().UTC()
	id := domaine.UserID(userID)
	sessions := sessionRepositoryStub{session: domaine.Session{
		ID:        domaine.SessionID("c1b2c3d4-e5f6-4711-8910-111213141516"),
		UserID:    id,
		ExpiresAt: now.Add(time.Hour),
	}}
	users := userReaderStub{user: domaine.User{ID: id}}
	roles := roleRepositoryStub{roles: []domaine.Role{role}}
	authenticator, err := application.NewAuthenticateSession(sessions, users, roles, testClock{now})
	if err != nil {
		t.Fatalf("NewAuthenticateSession() erreur inattendue: %v", err)
	}
	principal, err := authenticator.AuthenticateSession(context.Background(), "test-secret")
	if err != nil {
		t.Fatalf("AuthenticateSession() erreur inattendue: %v", err)
	}
	return principal
}
