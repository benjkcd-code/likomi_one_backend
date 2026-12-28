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
	classeJoinID  = "11111111-1111-4111-8111-111111111111"
	eleveJoinID   = "22222222-2222-4222-8222-222222222222"
	autreClasseID = "33333333-3333-4333-8333-333333333333"
)

type classJoinRepositoryStub struct {
	outcome          ClassJoinOutcome
	err              error
	tokenHash        string
	codeHash         string
	sessionTokenHash string
	sessionExpiresAt time.Time
	sessionStudentID domaine.UserID
	requests         []ClassJoinRequest
	memberships      []StudentClassMembership
	decisionErr      error
	decision         string
	decisionClass    string
	decisionStudent  string
	appels           int
}

type classJoinRealtimeBroadcasterStub struct {
	studentID      string
	classID        string
	acceptedCalls  int
	requestedCalls int
	err            error
}

func (s *classJoinRealtimeBroadcasterStub) PublishClassJoinAccepted(
	_ context.Context,
	studentID string,
) error {
	s.acceptedCalls++
	s.studentID = studentID
	return s.err
}

func (s *classJoinRealtimeBroadcasterStub) PublishClassJoinRequested(
	_ context.Context,
	classID string,
) error {
	s.requestedCalls++
	s.classID = classID
	return s.err
}

func (s *classJoinRepositoryStub) JoinClassWithToken(
	_ context.Context,
	tokenHash, codeHash, sessionTokenHash string,
	sessionExpiresAt time.Time,
) (ClassJoinOutcome, error) {
	s.appels++
	s.tokenHash = tokenHash
	s.codeHash = codeHash
	s.sessionTokenHash = sessionTokenHash
	s.sessionExpiresAt = sessionExpiresAt
	return s.outcome, s.err
}

func (s *classJoinRepositoryStub) JoinClassWithSession(
	_ context.Context,
	studentID domaine.UserID,
	codeHash string,
) (ClassJoinOutcome, error) {
	s.appels++
	s.sessionStudentID = studentID
	s.codeHash = codeHash
	return s.outcome, s.err
}

func (s *classJoinRepositoryStub) ListClassJoinRequests(
	_ context.Context,
	_ domaine.UserID,
	classID string,
) ([]ClassJoinRequest, error) {
	s.appels++
	s.decisionClass = classID
	return s.requests, s.err
}

func (s *classJoinRepositoryStub) ListStudentClassMemberships(
	_ context.Context,
	_ domaine.UserID,
) ([]StudentClassMembership, error) {
	s.appels++
	return s.memberships, s.err
}

func (s *classJoinRepositoryStub) DecideClassJoinRequest(
	_ context.Context,
	_ domaine.UserID,
	classID, studentID, decision string,
) error {
	s.appels++
	s.decisionClass = classID
	s.decisionStudent = studentID
	s.decision = decision
	return s.decisionErr
}

func TestJoinClassTransmetLeJetonEtLeCodeHashes(t *testing.T) {
	repository := &classJoinRepositoryStub{outcome: ClassJoinOutcome{
		Status:     ClassMembershipPending,
		ClassID:    classeJoinID,
		ClassName:  "3e B",
		ClassLevel: "3e",
		SchoolName: "Collège Bo-yekoli",
	}}
	service, err := NewJoinClass(repository)
	if err != nil {
		t.Fatal(err)
	}

	resultat, err := service.Execute(context.Background(), "jeton-opaque", "ab3d-7k9m")
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if resultat.Status != ClassMembershipPending || resultat.Class.Name != "3e B" {
		t.Fatalf("résultat inattendu: %+v", resultat)
	}
	if resultat.AccessToken == "" {
		t.Fatal("le rattachement doit renvoyer le jeton de session élève")
	}
	sessionTokenHash := sha256.Sum256([]byte(resultat.AccessToken))
	if repository.sessionTokenHash != hex.EncodeToString(sessionTokenHash[:]) {
		t.Fatal("l'empreinte persistée ne correspond pas au jeton de session renvoyé")
	}
	if !repository.sessionExpiresAt.Equal(resultat.ExpiresAt) ||
		resultat.ExpiresAt.Before(time.Now().UTC().Add(studentSessionLifetime-time.Second)) ||
		resultat.ExpiresAt.After(time.Now().UTC().Add(studentSessionLifetime+time.Second)) {
		t.Fatalf("expiration de session inattendue: %s", resultat.ExpiresAt)
	}

	jetonAttendu, err := domaine.HashJoinToken("jeton-opaque")
	if err != nil {
		t.Fatal(err)
	}
	codeAttendu, err := domaine.HashClassJoinCode("AB3D-7K9M")
	if err != nil {
		t.Fatal(err)
	}
	if repository.tokenHash != jetonAttendu {
		t.Fatalf("empreinte du jeton = %q", repository.tokenHash)
	}
	if repository.codeHash != codeAttendu {
		t.Fatalf("empreinte du code = %q", repository.codeHash)
	}
}

func TestJoinClassWithStudentSessionRequiresStudentRole(t *testing.T) {
	repository := &classJoinRepositoryStub{outcome: ClassJoinOutcome{
		Status:    ClassMembershipPending,
		ClassID:   classeJoinID,
		ClassName: "3e B",
	}}
	service, err := NewJoinClass(repository)
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.ExecuteForStudent(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		"ab3d-7k9m",
	)
	if err != nil {
		t.Fatalf("ExecuteForStudent() erreur inattendue: %v", err)
	}
	expectedCodeHash, err := domaine.HashClassJoinCode("AB3D-7K9M")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != ClassMembershipPending ||
		result.Class.Name != "3e B" ||
		result.AccessToken != "" ||
		repository.appels != 1 ||
		repository.sessionStudentID.String() != testUserID ||
		repository.codeHash != expectedCodeHash {
		t.Fatalf("rattachement par session inattendu: result=%+v repository=%+v", result, repository)
	}

	if _, err := service.ExecuteForStudent(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		"AB3D-7K9M",
	); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("ExecuteForStudent() = %v, attendu ErrStudentRoleRequired", err)
	}
	if repository.appels != 1 {
		t.Fatal("le compte professeur ne doit pas atteindre le repository")
	}
}

func TestJoinClassRefuseUnJetonVideSansAppelerLeRepository(t *testing.T) {
	repository := &classJoinRepositoryStub{}
	service, err := NewJoinClass(repository)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(context.Background(), "   ", "AB3D-7K9M"); !errors.Is(err, ErrJoinTokenInvalid) {
		t.Fatalf("erreur = %v, attendue jeton invalide", err)
	}
	if repository.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestJoinClassRefuseUnCodeMalForme(t *testing.T) {
	service, err := NewJoinClass(&classJoinRepositoryStub{})
	if err != nil {
		t.Fatal(err)
	}

	for _, code := range []string{"", "K7P-2QX", "AB3D7K9", "AB3D7K9MX!"} {
		if _, err := service.Execute(context.Background(), "jeton", code); !errors.Is(err, ErrClassCodeInvalid) {
			t.Fatalf("%q : erreur = %v, attendue code invalide", code, err)
		}
	}
}

func TestJoinClassPropageLesErreursMetier(t *testing.T) {
	cas := map[string]error{
		"jeton consommé":  ErrJoinTokenInvalid,
		"classe inconnue": ErrClassCodeInvalid,
		"code expiré":     ErrClassCodeExpired,
		"classe fermée":   ErrClassClosed,
		"classe pleine":   ErrClassFull,
	}
	for nom, attendu := range cas {
		t.Run(nom, func(t *testing.T) {
			service, err := NewJoinClass(&classJoinRepositoryStub{err: attendu})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Execute(context.Background(), "jeton", "AB3D-7K9M"); !errors.Is(err, attendu) {
				t.Fatalf("erreur = %v, attendue %v", err, attendu)
			}
		})
	}
}

func TestListClassJoinRequestsExigeLeRoleProfesseur(t *testing.T) {
	service, err := NewListClassJoinRequests(&classJoinRepositoryStub{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		classeJoinID,
	); !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("erreur = %v, attendu rôle professeur", err)
	}
}

func TestListClassJoinRequestsRefuseUnIdentifiantInvalide(t *testing.T) {
	service, err := NewListClassJoinRequests(&classJoinRepositoryStub{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		"pas-un-uuid",
	); !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("erreur = %v, attendu classe introuvable", err)
	}
}

func TestListClassJoinRequestsRenvoieUneListeVide(t *testing.T) {
	service, err := NewListClassJoinRequests(&classJoinRepositoryStub{})
	if err != nil {
		t.Fatal(err)
	}

	demandes, err := service.Execute(context.Background(), teacherPrincipal(), classeJoinID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if demandes == nil || len(demandes) != 0 {
		t.Fatalf("liste inattendue: %+v", demandes)
	}
}

func TestListStudentClassMembershipsExigeLeRoleEleve(t *testing.T) {
	repository := &classJoinRepositoryStub{}
	service, err := NewListStudentClassMemberships(repository)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), teacherPrincipal()); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("Execute() = %v, attendu ErrStudentRoleRequired", err)
	}
	if repository.appels != 0 {
		t.Fatal("le repository ne doit pas être appelé sans rôle élève")
	}
}

func TestListStudentClassMembershipsRenvoieLesStatutsDeLEleve(t *testing.T) {
	want := []StudentClassMembership{{
		ClassID:     classeJoinID,
		Status:      ClassMembershipPending,
		RequestedAt: time.Now().UTC(),
	}}
	repository := &classJoinRepositoryStub{memberships: want}
	service, err := NewListStudentClassMemberships(repository)
	if err != nil {
		t.Fatal(err)
	}
	got, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("adhésions = %+v, attendu %+v", got, want)
	}
}

func TestDecideClassJoinRequestAccepteEtRefuse(t *testing.T) {
	for _, decision := range []string{"active", "REFUSED"} {
		repository := &classJoinRepositoryStub{}
		service, err := NewDecideClassJoinRequest(repository)
		if err != nil {
			t.Fatal(err)
		}

		if err := service.Execute(
			context.Background(),
			teacherPrincipal(),
			classeJoinID,
			eleveJoinID,
			decision,
		); err != nil {
			t.Fatalf("Execute(%q) erreur inattendue: %v", decision, err)
		}
		if repository.decisionClass != classeJoinID || repository.decisionStudent != eleveJoinID {
			t.Fatalf("cible inattendue: %+v", repository)
		}
		if repository.decision != "active" && repository.decision != "refused" {
			t.Fatalf("décision transmise inattendue: %q", repository.decision)
		}
	}
}

func TestDecideClassJoinRequestDiffuseUneAcceptation(t *testing.T) {
	repository := &classJoinRepositoryStub{}
	broadcaster := &classJoinRealtimeBroadcasterStub{}
	service, err := NewDecideClassJoinRequest(repository, broadcaster)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
		"11111111-2222-4333-8444-555555555555",
		ClassMembershipActive,
	); err != nil {
		t.Fatal(err)
	}
	if broadcaster.acceptedCalls != 1 ||
		broadcaster.studentID != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("diffusion inattendue: %+v", broadcaster)
	}
}

func TestJoinClassDiffuseUneDemandeEnAttente(t *testing.T) {
	repository := &classJoinRepositoryStub{outcome: ClassJoinOutcome{
		Status:     ClassMembershipPending,
		ClassID:    classeJoinID,
		ClassName:  "3e B",
		ClassLevel: "3e",
		SchoolName: "Collège",
	}}
	broadcaster := &classJoinRealtimeBroadcasterStub{}
	service, err := NewJoinClass(repository, broadcaster)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(
		context.Background(),
		"jeton-opaque",
		"ab3d-7k9m",
	); err != nil {
		t.Fatal(err)
	}
	if broadcaster.requestedCalls != 1 || broadcaster.classID != classeJoinID {
		t.Fatalf("diffusion inattendue: %+v", broadcaster)
	}
}

func TestDecideClassJoinRequestRefuseUneDecisionInconnue(t *testing.T) {
	repository := &classJoinRepositoryStub{}
	service, err := NewDecideClassJoinRequest(repository)
	if err != nil {
		t.Fatal(err)
	}

	if err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		classeJoinID,
		eleveJoinID,
		"peut-être",
	); !errors.Is(err, ErrJoinDecisionInvalid) {
		t.Fatalf("erreur = %v, attendu décision invalide", err)
	}
	if repository.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestDecideClassJoinRequestSignaleUneDemandeInconnue(t *testing.T) {
	service, err := NewDecideClassJoinRequest(&classJoinRepositoryStub{
		decisionErr: ErrJoinRequestNotFound,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		classeJoinID,
		eleveJoinID,
		"active",
	); !errors.Is(err, ErrJoinRequestNotFound) {
		t.Fatalf("erreur = %v, attendu demande introuvable", err)
	}
}

var _ ClassJoinRepository = (*classJoinRepositoryStub)(nil)
