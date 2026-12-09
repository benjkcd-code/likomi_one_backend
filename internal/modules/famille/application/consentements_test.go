package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/famille/domain"
)

const (
	testStudentID = "9ac6b527-1af4-4d3e-80ee-252857c97501"
	testParentID  = "b9de4ed0-9f06-4c8f-a5e2-d19bf980bf11"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Maintenant() time.Time { return c.now }

type consentRepositoryStub struct {
	record            ConsentRecord
	invitation        Invitation
	createdID         string
	createTokenHash   string
	createRequestedAt time.Time
	createExpiresAt   time.Time
	readTokenHash     string
	decisionTokenHash string
	decisionParentID  string
	decisionValue     domaine.Decision
	decisionAt        time.Time
	decideResult      DecisionResult
	readErr           error
	createErr         error
	invitationErr     error
	decisionErr       error
	decisionCalls     int
}

func (s *consentRepositoryStub) ReadStudentConsent(context.Context, string) (ConsentRecord, error) {
	return s.record, s.readErr
}

func (s *consentRepositoryStub) CreateOrRotateConsent(
	_ context.Context,
	_ string,
	tokenHash string,
	requestedAt time.Time,
	expiresAt time.Time,
) (string, error) {
	s.createTokenHash = tokenHash
	s.createRequestedAt = requestedAt
	s.createExpiresAt = expiresAt
	return s.createdID, s.createErr
}

func (s *consentRepositoryStub) ReadInvitation(_ context.Context, tokenHash string) (Invitation, error) {
	s.readTokenHash = tokenHash
	return s.invitation, s.invitationErr
}

func (s *consentRepositoryStub) DecideConsent(
	_ context.Context,
	tokenHash, parentID string,
	decision domaine.Decision,
	now time.Time,
) (DecisionResult, error) {
	s.decisionCalls++
	s.decisionTokenHash = tokenHash
	s.decisionParentID = parentID
	s.decisionValue = decision
	s.decisionAt = now
	return s.decideResult, s.decisionErr
}

func TestCreateOrRenewGeneratesOpaqueHashedReferenceAnd24HourExpiry(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	repository := &consentRepositoryStub{createdID: "consent-id"}
	service, err := NewConsentService(repository, fixedClock{now: now})
	if err != nil {
		t.Fatal(err)
	}

	invitation, reference, err := service.CreateOrRenew(context.Background(), Actor{
		UserID: testStudentID,
		Roles:  []string{"student"},
	})
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(reference))
	if len(reference) != 43 ||
		invitation.ID != "consent-id" ||
		invitation.Status != domaine.ConsentPending ||
		repository.createTokenHash != hex.EncodeToString(digest[:]) ||
		repository.createTokenHash == reference ||
		!repository.createRequestedAt.Equal(now) ||
		!repository.createExpiresAt.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("référence ou expiration inattendue: invitation=%+v reference_len=%d repository=%+v",
			invitation, len(reference), repository)
	}
}

func TestCreateOrRenewRejectsNonStudentBeforeRepository(t *testing.T) {
	repository := &consentRepositoryStub{}
	service, err := NewConsentService(repository, fixedClock{now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := service.CreateOrRenew(context.Background(), Actor{UserID: testParentID, Roles: []string{"parent"}}); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("CreateOrRenew() = %v, attendu ErrStudentRoleRequired", err)
	}
	if repository.createTokenHash != "" {
		t.Fatal("le repository a été appelé pour un acteur non autorisé")
	}
}

func TestReadInvitationRejectsExpiredReferenceWithoutRecordingDecision(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	repository := &consentRepositoryStub{
		invitation: Invitation{
			ID:        "consent-id",
			Status:    domaine.ConsentPending,
			ExpiresAt: now,
		},
	}
	service, err := NewConsentService(repository, fixedClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	reference, err := newReference()
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.ReadPublicInvitation(context.Background(), reference)
	if !errors.Is(err, ErrConsentExpired) ||
		repository.decisionCalls != 0 ||
		repository.readTokenHash == reference {
		t.Fatalf("la consultation a modifié ou mal interprété la demande: err=%v repository=%+v",
			err, repository)
	}
}

func TestDecideRequiresParentRoleAndHashesReference(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	repository := &consentRepositoryStub{
		decideResult: DecisionResult{ID: "consent-id", DecidedAt: now},
	}
	service, err := NewConsentService(repository, fixedClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	reference, err := newReference()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Decide(context.Background(), Actor{UserID: testParentID, Roles: []string{"student"}}, reference, "accepted"); !errors.Is(err, ErrParentRoleRequired) {
		t.Fatalf("Decide() = %v, attendu ErrParentRoleRequired", err)
	}
	if repository.decisionCalls != 0 {
		t.Fatal("le repository a été appelé pour un acteur sans rôle parent")
	}

	result, err := service.Decide(context.Background(), Actor{
		UserID: testParentID,
		Roles:  []string{"parent"},
	}, reference, "accepted")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(reference))
	if result.Status != domaine.ConsentApproved ||
		repository.decisionCalls != 1 ||
		repository.decisionTokenHash != hex.EncodeToString(digest[:]) ||
		repository.decisionTokenHash == reference ||
		repository.decisionParentID != testParentID ||
		repository.decisionValue != domaine.DecisionAccepted {
		t.Fatalf("décision inattendue: result=%+v repository=%+v", result, repository)
	}
}

func TestStatusSeparatesNoGuardianFromNotRequestedAndExpired(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	service, err := NewConsentService(&consentRepositoryStub{}, fixedClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	noGuardian, status, err := service.Status(context.Background(), Actor{
		UserID: testStudentID,
		Roles:  []string{"student"},
	})
	if err != nil || status != domaine.ConsentNoGuardian || noGuardian.HasVerifiedGuardian {
		t.Fatalf("statut sans tuteur inattendu: record=%+v status=%q err=%v", noGuardian, status, err)
	}

	repository := &consentRepositoryStub{record: ConsentRecord{HasVerifiedGuardian: true}}
	service, err = NewConsentService(repository, fixedClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	_, status, err = service.Status(context.Background(), Actor{UserID: testStudentID, Roles: []string{"student"}})
	if err != nil || status != domaine.ConsentNotRequested {
		t.Fatalf("statut sans demande inattendu: %q, err=%v", status, err)
	}

	expiredAt := now
	repository.record = ConsentRecord{
		Status:    "pending",
		ExpiresAt: &expiredAt,
	}
	_, status, err = service.Status(context.Background(), Actor{UserID: testStudentID, Roles: []string{"student"}})
	if err != nil || status != domaine.ConsentExpired {
		t.Fatalf("statut expiré inattendu: %q, err=%v", status, err)
	}
}
