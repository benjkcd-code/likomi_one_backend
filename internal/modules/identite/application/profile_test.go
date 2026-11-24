package application

import (
	"context"
	"errors"
	"testing"

	"github.com/amarie/likomi-one-backend/internal/commun/autorisation"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const testUserID = "a1b2c3d4-e5f6-4711-8910-111213141516"
const otherUserID = "b1b2c3d4-e5f6-4711-8910-111213141516"

type profileReaderStub struct {
	user  domaine.User
	err   error
	calls int
	id    *domaine.UserID
}

func (s *profileReaderStub) ReadProfile(_ context.Context, id domaine.UserID) (domaine.User, error) {
	s.calls++
	if s.err != nil {
		return domaine.User{}, s.err
	}
	user := s.user
	user.ID = id
	if s.id != nil {
		user.ID = *s.id
	}
	return user, nil
}

type profileAuthorizerStub struct {
	err       error
	calls     int
	principal Principal
	targetID  domaine.UserID
}

func (s *profileAuthorizerStub) AuthorizeProfileRead(_ context.Context, principal Principal, targetID domaine.UserID) error {
	s.calls++
	s.principal = principal
	s.targetID = targetID
	return s.err
}

type profileRolePolicy struct {
	required domaine.Role
}

func (p profileRolePolicy) AuthorizeProfileRead(_ context.Context, principal Principal, _ domaine.UserID) error {
	if !principal.HasRole(p.required) {
		return autorisation.ErrDenied
	}
	return nil
}

type profileOwnerPolicy struct{}

func (profileOwnerPolicy) AuthorizeProfileRead(_ context.Context, principal Principal, targetID domaine.UserID) error {
	if principal.UserID() != targetID {
		return errors.New("accès à cette ressource refusé")
	}
	return nil
}

func TestGetProfileAuthoriseAvantLectureEtRetourneUneVueSansSecrets(t *testing.T) {
	reader := &profileReaderStub{user: domaine.User{
		FirstName: "Ada",
		LastName:  "Lovelace",
		Phone:     stringPointer("+33123456789"),
		Email:     stringPointer("ada@example.test"),
	}}
	authorizer := &profileAuthorizerStub{}
	service, err := NewGetProfile(reader, authorizer)
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	principal := authenticatedPrincipal(testUserID, domaine.RoleParent)
	profile, err := service.Consulter(context.Background(), principal, otherUserID)
	if err != nil {
		t.Fatalf("Consulter() erreur inattendue: %v", err)
	}
	if reader.calls != 1 || authorizer.calls != 1 {
		t.Fatalf("appels inattendus: autorisation=%d lecture=%d", authorizer.calls, reader.calls)
	}
	if profile.UserID.String() != otherUserID || profile.FirstName != "Ada" {
		t.Fatalf("profil inattendu: %+v", profile)
	}
	if authorizer.principal.UserID().String() != testUserID || authorizer.targetID.String() != otherUserID {
		t.Fatalf("l'autorisation n'a pas reçu l'identité authentifiée et la cible: %+v, %s", authorizer.principal, authorizer.targetID)
	}
}

func TestGetProfileNeLitPasSansAutorisation(t *testing.T) {
	denied := errors.New("accès refusé")
	reader := &profileReaderStub{}
	service, err := NewGetProfile(reader, &profileAuthorizerStub{err: denied})
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	if _, err := service.Consulter(context.Background(), authenticatedPrincipal(testUserID, domaine.RoleParent), otherUserID); !errors.Is(err, denied) {
		t.Fatalf("erreur = %v, attendu %v", err, denied)
	}
	if reader.calls != 0 {
		t.Fatal("le profil a été lu malgré le refus d'autorisation")
	}
}

func TestGetProfileRejetteIdentifiantInvalideAvantLesPorts(t *testing.T) {
	reader := &profileReaderStub{}
	authorizer := &profileAuthorizerStub{}
	service, err := NewGetProfile(reader, authorizer)
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	if _, err := service.Consulter(context.Background(), Principal{}, otherUserID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("erreur = %v, attendu ErrUnauthenticated", err)
	}
	if reader.calls != 0 || authorizer.calls != 0 {
		t.Fatal("les ports ne doivent pas être appelés sans principal authentifié")
	}
}

func TestGetProfileRejetteUnProfilRetourneSousUnAutreIdentifiant(t *testing.T) {
	wrongID, err := domaine.ParseUserID(testUserID)
	if err != nil {
		t.Fatal(err)
	}
	reader := &profileReaderStub{id: &wrongID}
	service, err := NewGetProfile(reader, &profileAuthorizerStub{})
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	if _, err := service.Consulter(context.Background(), authenticatedPrincipal(testUserID, domaine.RoleParent), otherUserID); !errors.Is(err, domaine.ErrProfileIdentityMismatch) {
		t.Fatalf("erreur = %v, attendu ErrProfileIdentityMismatch", err)
	}
}

func TestGetProfilePassesAuthenticatedSubjectNotClientSuppliedActorID(t *testing.T) {
	reader := &profileReaderStub{}
	authorizer := &profileAuthorizerStub{}
	service, err := NewGetProfile(reader, authorizer)
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	caller := authenticatedPrincipal(testUserID, domaine.RoleStudent)
	if _, err := service.Consulter(context.Background(), caller, otherUserID); err != nil {
		t.Fatalf("Consulter() erreur inattendue: %v", err)
	}
	if authorizer.principal.UserID().String() != testUserID {
		t.Fatalf("l'identité du demandeur a été altérée: %s", authorizer.principal.UserID())
	}
	if authorizer.targetID.String() != otherUserID {
		t.Fatalf("la cible n'a pas été vérifiée par la politique: %s", authorizer.targetID)
	}
}

func TestGetProfileReturnsBeforeDataAccessWhenModulePolicyDenies(t *testing.T) {
	reader := &profileReaderStub{}
	denied := errors.New("accès à cette ressource refusé")
	authorizer := &profileAuthorizerStub{err: denied}
	service, err := NewGetProfile(reader, authorizer)
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	principal := authenticatedPrincipal(testUserID, domaine.RoleStudent)
	if _, err := service.Consulter(context.Background(), principal, otherUserID); !errors.Is(err, denied) {
		t.Fatalf("erreur = %v, attendu %v", err, denied)
	}
	if authorizer.calls != 1 || reader.calls != 0 {
		t.Fatalf("ordre d'exécution incorrect: autorisation=%d lecture=%d", authorizer.calls, reader.calls)
	}
}

func TestProfilePolicyCanDenyAuthenticatedPrincipalWithoutRequiredRole(t *testing.T) {
	reader := &profileReaderStub{}
	service, err := NewGetProfile(reader, profileRolePolicy{required: domaine.RoleParent})
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	principal := authenticatedPrincipal(testUserID, domaine.RoleStudent)
	if _, err := service.Consulter(context.Background(), principal, otherUserID); !errors.Is(err, autorisation.ErrDenied) {
		t.Fatal("une politique de module doit pouvoir refuser un principal sans le rôle attendu")
	}
	if reader.calls != 0 {
		t.Fatal("le profil ne doit pas être lu après un refus fondé sur la politique du module")
	}
}

func TestProfileOwnerPolicyDeniesResourceOwnedByAnotherUser(t *testing.T) {
	reader := &profileReaderStub{}
	service, err := NewGetProfile(reader, profileOwnerPolicy{})
	if err != nil {
		t.Fatalf("NewGetProfile() erreur inattendue: %v", err)
	}

	principal := authenticatedPrincipal(testUserID, domaine.RoleStudent)
	if _, err := service.Consulter(context.Background(), principal, otherUserID); err == nil {
		t.Fatal("la politique de ressource doit refuser le profil d'un autre utilisateur")
	}
	if reader.calls != 0 {
		t.Fatal("la ressource d'un autre propriétaire ne doit pas être lue")
	}
}

func TestPrincipalRejectsUnknownRole(t *testing.T) {
	principal := authenticatedPrincipal(testUserID, domaine.Role("admin"))
	if principal.IsAuthenticated() {
		t.Fatal("un principal contenant un rôle inconnu ne doit pas être accepté")
	}
}

func authenticatedPrincipal(userID string, roles ...domaine.Role) Principal {
	return Principal{
		userID:    domaine.UserID(userID),
		sessionID: domaine.SessionID("c1b2c3d4-e5f6-4711-8910-111213141516"),
		roles:     roles,
	}
}

func stringPointer(value string) *string {
	return &value
}
