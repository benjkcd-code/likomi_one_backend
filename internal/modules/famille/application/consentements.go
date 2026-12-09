package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/famille/domain"
)

const ConsentReferenceLifetime = 24 * time.Hour

var (
	ErrUnauthenticated       = errors.New("session non valide")
	ErrStudentRoleRequired   = errors.New("le rôle élève est requis")
	ErrParentRoleRequired    = errors.New("le rôle parent est requis")
	ErrConsentNotFound       = errors.New("demande de consentement introuvable")
	ErrConsentExpired        = errors.New("demande de consentement expirée")
	ErrConsentConflict       = errors.New("décision de consentement contradictoire")
	ErrGuardianNotVerified   = errors.New("lien parent-enfant vérifié requis")
	ErrConsentAlreadyGranted = errors.New("le consentement est déjà accordé")
)

type Actor struct {
	UserID string
	Roles  []string
}

func (a Actor) IsAuthenticated() bool {
	return domaine.ValidateUserID(a.UserID) == nil
}

func (a Actor) HasRole(role string) bool {
	for _, current := range a.Roles {
		if current == role {
			return true
		}
	}
	return false
}

type ConsentRecord struct {
	ID                  string
	Status              string
	RequestedAt         time.Time
	ExpiresAt           *time.Time
	HasVerifiedGuardian bool
}

type Invitation struct {
	ID          string
	FirstName   string
	LastName    string
	Status      domaine.ConsentStatus
	RequestedAt time.Time
	ExpiresAt   time.Time
}

type DecisionResult struct {
	ID        string
	Status    domaine.ConsentStatus
	DecidedAt time.Time
}

type ConsentRepository interface {
	ReadStudentConsent(context.Context, string) (ConsentRecord, error)
	CreateOrRotateConsent(context.Context, string, string, time.Time, time.Time) (string, error)
	ReadInvitation(context.Context, string) (Invitation, error)
	DecideConsent(context.Context, string, string, domaine.Decision, time.Time) (DecisionResult, error)
}

type ConsentService struct {
	repository ConsentRepository
	clock      horloge.Horloge
}

func NewConsentService(repository ConsentRepository, clock horloge.Horloge) (*ConsentService, error) {
	if repository == nil {
		return nil, fmt.Errorf("le repository des consentements est requis")
	}
	if clock == nil {
		return nil, fmt.Errorf("l'horloge est requise")
	}
	return &ConsentService{repository: repository, clock: clock}, nil
}

func (s *ConsentService) Status(ctx context.Context, actor Actor) (ConsentRecord, domaine.ConsentStatus, error) {
	if err := requireActor(actor, "student"); err != nil {
		return ConsentRecord{}, "", err
	}
	record, err := s.repository.ReadStudentConsent(ctx, actor.UserID)
	if errors.Is(err, ErrConsentNotFound) {
		return ConsentRecord{HasVerifiedGuardian: false}, domaine.ConsentNoGuardian, nil
	}
	if err != nil {
		return ConsentRecord{}, "", fmt.Errorf("lire le statut du consentement: %w", err)
	}

	switch record.Status {
	case "accepted":
		return record, domaine.ConsentApproved, nil
	case "refused":
		return record, domaine.ConsentRejected, nil
	case "not_my_child":
		return record, domaine.ConsentNotMyChild, nil
	case "pending":
		status := (domaine.Consent{Status: domaine.ConsentPending, ExpiresAt: record.ExpiresAt}).
			EffectiveStatus(s.clock.Maintenant())
		return record, status, nil
	case "":
		if !record.HasVerifiedGuardian {
			return record, domaine.ConsentNoGuardian, nil
		}
		return record, domaine.ConsentNotRequested, nil
	default:
		return ConsentRecord{}, "", fmt.Errorf("statut de consentement PostgreSQL inconnu %q", record.Status)
	}
}

func (s *ConsentService) CreateOrRenew(ctx context.Context, actor Actor) (Invitation, string, error) {
	if err := requireActor(actor, "student"); err != nil {
		return Invitation{}, "", err
	}

	now := s.clock.Maintenant().UTC()
	token, err := newReference()
	if err != nil {
		return Invitation{}, "", fmt.Errorf("générer la référence de consentement: %w", err)
	}
	expiresAt := now.Add(ConsentReferenceLifetime)
	id, err := s.repository.CreateOrRotateConsent(
		ctx,
		actor.UserID,
		hashReference(token),
		now,
		expiresAt,
	)
	if errors.Is(err, ErrConsentAlreadyGranted) {
		return Invitation{}, "", ErrConsentAlreadyGranted
	}
	if err != nil {
		return Invitation{}, "", fmt.Errorf("créer la demande de consentement: %w", err)
	}
	return Invitation{
		ID:        id,
		Status:    domaine.ConsentPending,
		ExpiresAt: expiresAt,
	}, token, nil
}

func (s *ConsentService) ReadPublicInvitation(ctx context.Context, reference string) (Invitation, error) {
	hash, err := hashReferenceValidated(reference)
	if err != nil {
		return Invitation{}, err
	}
	invitation, err := s.repository.ReadInvitation(ctx, hash)
	if err != nil {
		return Invitation{}, err
	}
	if !invitation.ExpiresAt.After(s.clock.Maintenant()) {
		return Invitation{}, ErrConsentExpired
	}
	return invitation, nil
}

func (s *ConsentService) Decide(
	ctx context.Context,
	actor Actor,
	reference string,
	value string,
) (DecisionResult, error) {
	if err := requireActor(actor, "parent"); err != nil {
		return DecisionResult{}, err
	}
	decision, err := domaine.ParseDecision(value)
	if err != nil {
		return DecisionResult{}, err
	}
	hash, err := hashReferenceValidated(reference)
	if err != nil {
		return DecisionResult{}, err
	}
	result, err := s.repository.DecideConsent(
		ctx,
		hash,
		actor.UserID,
		decision,
		s.clock.Maintenant().UTC(),
	)
	if err != nil {
		return DecisionResult{}, err
	}
	if decision == domaine.DecisionAccepted {
		result.Status = domaine.ConsentApproved
	} else {
		result.Status = domaine.ConsentRejected
	}
	return result, nil
}

func requireActor(actor Actor, role string) error {
	if !actor.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !actor.HasRole(role) {
		if role == "student" {
			return ErrStudentRoleRequired
		}
		return ErrParentRoleRequired
	}
	return nil
}

func newReference() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}

func hashReference(reference string) string {
	digest := sha256.Sum256([]byte(reference))
	return hex.EncodeToString(digest[:])
}

func hashReferenceValidated(reference string) (string, error) {
	if len(reference) != 43 || strings.TrimSpace(reference) != reference {
		return "", domaine.ErrInvalidConsentReference
	}
	decoded, err := base64.RawURLEncoding.DecodeString(reference)
	if err != nil || len(decoded) != 32 {
		return "", domaine.ErrInvalidConsentReference
	}
	return hashReference(reference), nil
}
