package identite

import (
	"errors"
	"time"
)

var ErrUserNotFound = errors.New("utilisateur introuvable")
var ErrProfileIdentityMismatch = errors.New("le repository a retourné un autre utilisateur")
var ErrPreferencesNotFound = errors.New("préférences utilisateur introuvables")
var ErrSessionNotFound = errors.New("session introuvable")
var ErrRoleAlreadyAssigned = errors.New("rôle déjà attribué à l'utilisateur")

type User struct {
	ID              UserID
	FirstName       string
	LastName        string
	Phone           *string
	Email           *string
	Gender          *string
	BirthDate       *time.Time
	TermsAcceptedAt *time.Time
	ProfileFileID   *string
	DeletedAt       *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
