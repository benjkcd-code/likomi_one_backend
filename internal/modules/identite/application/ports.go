package application

import (
	"context"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type ProfileReader interface {
	ReadProfile(context.Context, domaine.UserID) (domaine.User, error)
}

type UserReader interface {
	ReadUser(context.Context, domaine.UserID) (domaine.User, error)
}

type StudentAccountWriter interface {
	// CreateStudentAccount renvoie aussi si le jeton de rattachement a pu être
	// enregistré : sans la table dédiée, le compte est créé mais le
	// rattachement en ligne reste indisponible.
	CreateStudentAccount(
		context.Context,
		domaine.User,
		string,
		time.Time,
		string,
		time.Time,
	) (domaine.UserID, time.Time, bool, error)
}

type TeacherAccountWriter interface {
	CreateTeacherAccount(context.Context, domaine.User, string, string, time.Time) (domaine.UserID, string, string, time.Time, error)
}

type TeacherSchool struct {
	ID   string
	Name string
}

type TeacherSchoolRepository interface {
	AddTeacherSchool(context.Context, domaine.UserID, string) (TeacherSchool, error)
	ListTeacherSchools(context.Context, domaine.UserID) ([]TeacherSchool, error)
}

type ProfileAccessAuthorizer interface {
	AuthorizeProfileRead(context.Context, Principal, domaine.UserID) error
}

type ProfileFileReferenceAuthorizer interface {
	AuthorizeProfileFileReference(context.Context, domaine.UserID, string) error
}

type RoleRepository interface {
	ListRoles(context.Context, domaine.UserID) ([]domaine.Role, error)
	AssignRole(context.Context, domaine.UserID, domaine.Role) error
}

type PreferencesRepository interface {
	ReadPreferences(context.Context, domaine.UserID) (domaine.Preferences, error)
	SavePreferences(context.Context, domaine.Preferences) error
}

type SessionRepository interface {
	// FindSessionByTokenHash reçoit uniquement l'empreinte calculée par l'adaptateur de sécurité.
	FindSessionByTokenHash(context.Context, string) (domaine.Session, error)
	ListSessions(context.Context, domaine.UserID) ([]domaine.Session, error)
	RevokeSession(context.Context, domaine.SessionID, domaine.UserID) error
}

type ParentChildAccessAuthorizer interface {
	// AuthorizeChildAccess doit refuser par défaut et vérifier le lien ainsi que la politique de consentement approuvée.
	AuthorizeChildAccess(context.Context, Principal, domaine.UserID) error
}
