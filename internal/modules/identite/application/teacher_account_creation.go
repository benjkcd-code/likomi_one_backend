package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type TeacherRegistration struct {
	StudentRegistration
	TeacherCode string
}

type TeacherAccount struct {
	UserID      domaine.UserID
	SchoolID    string
	SchoolName  string
	CreatedAt   time.Time
	AccessToken string
	ExpiresAt   time.Time
}

type CreateTeacherAccount struct {
	writer TeacherAccountWriter
	clock  horloge.Horloge
}

const teacherSessionLifetime = 7 * 24 * time.Hour

func NewCreateTeacherAccount(writer TeacherAccountWriter, clock horloge.Horloge) (*CreateTeacherAccount, error) {
	if writer == nil {
		return nil, fmt.Errorf("le créateur de comptes professeur est requis")
	}
	if clock == nil {
		return nil, fmt.Errorf("l'horloge est requise")
	}
	return &CreateTeacherAccount{writer: writer, clock: clock}, nil
}

func (uc *CreateTeacherAccount) Execute(ctx context.Context, registration TeacherRegistration) (TeacherAccount, error) {
	user, err := normalizeRegistration(registration.StudentRegistration)
	if err != nil {
		return TeacherAccount{}, err
	}
	now := uc.clock.Maintenant().UTC()
	birthDate := registration.BirthDate.UTC()
	if birthDate.IsZero() || birthDate.After(now) {
		return TeacherAccount{}, ErrInvalidStudentRegistration
	}
	age := ageAt(birthDate, now)
	if age < 18 || age > 99 {
		return TeacherAccount{}, ErrInvalidStudentRegistration
	}
	birthDate = time.Date(birthDate.Year(), birthDate.Month(), birthDate.Day(), 0, 0, 0, 0, time.UTC)
	user.BirthDate = &birthDate
	user.TermsAcceptedAt = &now

	codeHash, err := domaine.HashTeacherCode(registration.TeacherCode)
	if err != nil {
		return TeacherAccount{}, ErrInvalidTeacherCode
	}
	accessToken, tokenHash, err := newSessionToken()
	if err != nil {
		return TeacherAccount{}, fmt.Errorf("générer le jeton de session: %w", err)
	}
	expiresAt := now.Add(teacherSessionLifetime)
	userID, schoolID, schoolName, createdAt, err := uc.writer.CreateTeacherAccount(ctx, user, codeHash, tokenHash, expiresAt)
	if errors.Is(err, domaine.ErrInvalidTeacherCode) {
		return TeacherAccount{}, ErrInvalidTeacherCode
	}
	if errors.Is(err, ErrInvalidTeacherCode) {
		return TeacherAccount{}, ErrInvalidTeacherCode
	}
	if err != nil {
		return TeacherAccount{}, err
	}
	return TeacherAccount{
		UserID:      userID,
		SchoolID:    schoolID,
		SchoolName:  schoolName,
		CreatedAt:   createdAt,
		AccessToken: accessToken,
		ExpiresAt:   expiresAt,
	}, nil
}

func newSessionToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(hash[:]), nil
}
