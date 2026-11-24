// Package identite exposes identity application contracts without exposing
// repositories or persistence details.
package identite

import (
	"context"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type Dependencies struct {
	Profiles    application.ProfileReader
	ProfileACL  application.ProfileAccessAuthorizer
	ChildAccess application.ParentChildAccessAuthorizer
	Users       application.UserReader
	Roles       application.RoleRepository
	Sessions    application.SessionRepository
	Clock       horloge.Horloge
}

type Module struct {
	profiles       application.ProfileService
	childAccess    application.ParentChildAccessAuthorizer
	authenticator  application.SessionAuthenticator
	sessionRevoker *application.RevokeOwnSession
}

func New(dependencies Dependencies) (*Module, error) {
	if dependencies.Profiles == nil {
		return nil, fmt.Errorf("le lecteur de profils est requis")
	}
	if dependencies.ProfileACL == nil {
		return nil, fmt.Errorf("l'autorisation de lecture des profils est requise")
	}
	if dependencies.ChildAccess == nil {
		return nil, fmt.Errorf("l'autorisation d'accès parent-enfant est requise")
	}
	if dependencies.Users == nil {
		return nil, fmt.Errorf("le lecteur utilisateur est requis")
	}
	if dependencies.Roles == nil {
		return nil, fmt.Errorf("le repository de rôles est requis")
	}
	if dependencies.Sessions == nil {
		return nil, fmt.Errorf("le repository de sessions est requis")
	}
	if dependencies.Clock == nil {
		return nil, fmt.Errorf("l'horloge est requise")
	}

	profiles, err := application.NewGetProfile(dependencies.Profiles, dependencies.ProfileACL)
	if err != nil {
		return nil, err
	}
	authenticator, err := application.NewAuthenticateSession(
		dependencies.Sessions,
		dependencies.Users,
		dependencies.Roles,
		dependencies.Clock,
	)
	if err != nil {
		return nil, err
	}
	sessionRevoker, err := application.NewRevokeOwnSession(dependencies.Sessions)
	if err != nil {
		return nil, err
	}
	return &Module{
		profiles:       profiles,
		childAccess:    dependencies.ChildAccess,
		authenticator:  authenticator,
		sessionRevoker: sessionRevoker,
	}, nil
}

func (m *Module) Profiles() application.ProfileService {
	return m.profiles
}

func (m *Module) SessionAuthenticator() application.SessionAuthenticator {
	return m.authenticator
}

func (m *Module) RevokeOwnSession() *application.RevokeOwnSession {
	return m.sessionRevoker
}

type ChildAccessAuthorizer interface {
	AuthorizeChildAccess(ctx context.Context, principal application.Principal, childID string) error
}

func (m *Module) AuthorizeChildAccess(ctx context.Context, principal application.Principal, childValue string) error {
	if !principal.IsAuthenticated() {
		return application.ErrUnauthenticated
	}
	childID, err := domaine.ParseUserID(childValue)
	if err != nil {
		return err
	}
	return m.childAccess.AuthorizeChildAccess(ctx, principal, childID)
}
