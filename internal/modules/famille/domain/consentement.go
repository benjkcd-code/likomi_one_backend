package famille

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

type ConsentStatus string

const (
	ConsentNoGuardian   ConsentStatus = "no_guardian"
	ConsentNotRequested ConsentStatus = "not_requested"
	ConsentPending      ConsentStatus = "pending"
	ConsentApproved     ConsentStatus = "approved"
	ConsentRejected     ConsentStatus = "rejected"
	ConsentExpired      ConsentStatus = "expired"
	ConsentNotMyChild   ConsentStatus = "not_my_child"
)

type Decision string

const (
	DecisionAccepted Decision = "accepted"
	DecisionRefused  Decision = "refused"
)

var (
	ErrInvalidConsentReference = errors.New("référence de consentement invalide")
	ErrInvalidDecision         = errors.New("décision de consentement invalide")
	ErrInvalidUserID           = errors.New("identifiant utilisateur invalide")
)

var userIDPattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`,
)

func ValidateUserID(value string) error {
	if !userIDPattern.MatchString(strings.TrimSpace(value)) {
		return ErrInvalidUserID
	}
	return nil
}

func ParseDecision(value string) (Decision, error) {
	switch Decision(value) {
	case DecisionAccepted, DecisionRefused:
		return Decision(value), nil
	default:
		return "", ErrInvalidDecision
	}
}

type Consent struct {
	ID          string
	Status      ConsentStatus
	RequestedAt time.Time
	ExpiresAt   *time.Time
}

func (c Consent) EffectiveStatus(now time.Time) ConsentStatus {
	switch c.Status {
	case ConsentApproved, ConsentRejected:
		return c.Status
	case ConsentPending:
		if c.ExpiresAt == nil || !c.ExpiresAt.After(now) {
			return ConsentExpired
		}
		return ConsentPending
	default:
		return ConsentNotRequested
	}
}
