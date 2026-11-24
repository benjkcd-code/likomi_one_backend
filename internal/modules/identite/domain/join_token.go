package identite

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
)

// ErrInvalidClassJoinCode signale un code de classe mal formé.
var ErrInvalidClassJoinCode = errors.New("code de classe invalide")

// NormalizeClassJoinCode normalise un code de classe : majuscules, sans tiret.
// Les codes de classe partagent l'alphabet et la longueur des codes professeur
// (8 caractères, soit XXXX-XXXX).
func NormalizeClassJoinCode(value string) (string, error) {
	normalized, err := normalizeAccessCode(value)
	if err != nil {
		return "", ErrInvalidClassJoinCode
	}
	return normalized, nil
}

// HashClassJoinCode produit l'empreinte stockée dans classes.join_code_hash.
func HashClassJoinCode(value string) (string, error) {
	normalized, err := NormalizeClassJoinCode(value)
	if err != nil {
		return "", err
	}
	return hashAccessCode(normalized)
}

// GenerateJoinToken crée un jeton opaque à usage unique et son empreinte.
// Le jeton clair n'est renvoyé qu'une fois, à la création du compte élève.
func GenerateJoinToken() (string, string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	hash, err := HashJoinToken(token)
	if err != nil {
		return "", "", err
	}
	return token, hash, nil
}

// HashJoinToken calcule l'empreinte SHA-256 d'un jeton de rattachement.
func HashJoinToken(token string) (string, error) {
	if token == "" {
		return "", ErrInvalidClassJoinCode
	}
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:]), nil
}
