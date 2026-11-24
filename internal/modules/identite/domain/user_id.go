package identite

import (
	"encoding/hex"
	"errors"
	"strings"
)

var ErrInvalidUserID = errors.New("identifiant utilisateur invalide")

type UserID string

func ParseUserID(value string) (UserID, error) {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return "", ErrInvalidUserID
	}

	compact := strings.ReplaceAll(value, "-", "")
	if len(compact) != 32 {
		return "", ErrInvalidUserID
	}
	if _, err := hex.DecodeString(compact); err != nil {
		return "", ErrInvalidUserID
	}

	return UserID(strings.ToLower(value)), nil
}

func (id UserID) String() string {
	return string(id)
}

func (id UserID) IsZero() bool {
	return id == ""
}
