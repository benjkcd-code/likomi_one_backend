package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/commun/autorisation"
	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var ErrUnauthenticated = errors.New("session non valide")

type Principal struct {
	userID    domaine.UserID
	sessionID domaine.SessionID
	roles     []domaine.Role
}

func (p Principal) UserID() domaine.UserID {
	return p.userID
}

func (p Principal) SessionID() domaine.SessionID {
	return p.sessionID
}

func (p Principal) Roles() []domaine.Role {
	return append([]domaine.Role(nil), p.roles...)
}

func (p Principal) HasRole(role domaine.Role) bool {
	for _, current := range p.roles {
		if current == role {
			return true
		}
	}
	return false
}

func (p Principal) IsAuthenticated() bool {
	if _, err := domaine.ParseUserID(p.userID.String()); err != nil {
		return false
	}
	if _, err := domaine.ParseSessionID(p.sessionID.String()); err != nil {
		return false
	}
	for _, role := range p.roles {
		if _, err := domaine.ParseRole(role.String()); err != nil {
			return false
		}
	}
	return true
}

func (p Principal) AuthorizationSubject() (autorisation.Subject, error) {
	if !p.IsAuthenticated() {
		return autorisation.Subject{}, ErrUnauthenticated
	}
	roles := make([]string, 0, len(p.roles))
	for _, role := range p.roles {
		roles = append(roles, role.String())
	}
	return autorisation.Subject{ID: p.userID.String(), Roles: roles}, nil
}

type SessionAuthenticator interface {
	AuthenticateSession(context.Context, string) (Principal, error)
}

type RevokeOwnSession struct {
	sessions SessionRepository
}

func NewRevokeOwnSession(sessions SessionRepository) (*RevokeOwnSession, error) {
	if sessions == nil {
		return nil, fmt.Errorf("le repository de sessions est requis")
	}
	return &RevokeOwnSession{sessions: sessions}, nil
}

func (uc *RevokeOwnSession) Execute(ctx context.Context, principal Principal, sessionID string) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	userID := principal.userID
	parsedSessionID, err := domaine.ParseSessionID(sessionID)
	if err != nil {
		return domaine.ErrInvalidSessionID
	}
	return uc.sessions.RevokeSession(ctx, parsedSessionID, userID)
}

type AuthenticateSession struct {
	sessions SessionRepository
	users    UserReader
	roles    RoleRepository
	clock    horloge.Horloge
}

func NewAuthenticateSession(
	sessions SessionRepository,
	users UserReader,
	roles RoleRepository,
	clock horloge.Horloge,
) (*AuthenticateSession, error) {
	if sessions == nil {
		return nil, fmt.Errorf("le repository de sessions est requis")
	}
	if users == nil {
		return nil, fmt.Errorf("le lecteur utilisateur est requis")
	}
	if roles == nil {
		return nil, fmt.Errorf("le repository de rôles est requis")
	}
	if clock == nil {
		return nil, fmt.Errorf("l'horloge est requise")
	}
	return &AuthenticateSession{sessions: sessions, users: users, roles: roles, clock: clock}, nil
}

func (uc *AuthenticateSession) AuthenticateSession(ctx context.Context, secret string) (Principal, error) {
	if secret == "" {
		return Principal{}, ErrUnauthenticated
	}

	digest := sha256.Sum256([]byte(secret))
	session, err := uc.sessions.FindSessionByTokenHash(ctx, hex.EncodeToString(digest[:]))
	if errors.Is(err, domaine.ErrSessionNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("rechercher la session: %w", err)
	}
	if !session.IsActiveAt(uc.clock.Maintenant()) {
		return Principal{}, ErrUnauthenticated
	}

	user, err := uc.users.ReadUser(ctx, session.UserID)
	if errors.Is(err, domaine.ErrUserNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("lire l'utilisateur de la session: %w", err)
	}
	if user.ID != session.UserID || user.DeletedAt != nil {
		return Principal{}, ErrUnauthenticated
	}

	roles, err := uc.roles.ListRoles(ctx, session.UserID)
	if errors.Is(err, domaine.ErrUserNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("lire les rôles de l'utilisateur: %w", err)
	}

	return Principal{
		userID:    session.UserID,
		sessionID: session.ID,
		roles:     append([]domaine.Role(nil), roles...),
	}, nil
}
