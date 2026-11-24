package identite

import (
	"errors"
	"time"
)

var ErrInvalidSessionID = errors.New("identifiant de session invalide")

type SessionID string

func ParseSessionID(value string) (SessionID, error) {
	userID, err := ParseUserID(value)
	if err != nil {
		return "", ErrInvalidSessionID
	}
	return SessionID(userID), nil
}

func (id SessionID) String() string {
	return string(id)
}

type Session struct {
	ID        SessionID
	UserID    UserID
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

func (s Session) IsActiveAt(now time.Time) bool {
	return s.RevokedAt == nil && s.ExpiresAt.After(now)
}
