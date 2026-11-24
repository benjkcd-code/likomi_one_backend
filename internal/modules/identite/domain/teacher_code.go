package identite

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const teacherCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
const teacherCodeLength = 8

var ErrInvalidTeacherCode = errors.New("code professeur invalide")

func NormalizeTeacherCode(value string) (string, error) {
	return normalizeAccessCode(value)
}

func HashTeacherCode(value string) (string, error) {
	return hashAccessCode(value)
}

func GenerateTeacherCode() (string, string, error) {
	return generateAccessCode()
}

func GenerateClassJoinCode() (string, string, error) {
	return generateAccessCode()
}

func normalizeAccessCode(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "-", "")
	if len(value) != teacherCodeLength {
		return "", ErrInvalidTeacherCode
	}
	for _, character := range value {
		if !strings.ContainsRune(teacherCodeAlphabet, character) {
			return "", ErrInvalidTeacherCode
		}
	}
	return value, nil
}

func hashAccessCode(value string) (string, error) {
	normalized, err := normalizeAccessCode(value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(hash[:]), nil
}

func generateAccessCode() (string, string, error) {
	random := make([]byte, teacherCodeLength)
	if _, err := rand.Read(random); err != nil {
		return "", "", err
	}
	characters := make([]byte, teacherCodeLength)
	for index, value := range random {
		characters[index] = teacherCodeAlphabet[int(value)&31]
	}
	raw := string(characters)
	code := raw[:4] + "-" + raw[4:]
	hash, err := hashAccessCode(code)
	if err != nil {
		return "", "", err
	}
	return code, hash, nil
}
