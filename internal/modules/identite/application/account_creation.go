package application

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidStudentRegistration = errors.New("inscription élève invalide")
	ErrAccountContactConflict     = errors.New("coordonnée déjà utilisée")
	ErrInvalidTeacherCode         = errors.New("code professeur invalide")
)

type StudentRegistration struct {
	FirstName     string
	LastName      string
	Phone         string
	Email         string
	Gender        string
	BirthDate     time.Time
	TermsAccepted bool
}

type StudentAccount struct {
	UserID      domaine.UserID
	CreatedAt   time.Time
	AccessToken string
	ExpiresAt   time.Time

	// JoinToken autorise uniquement le rattachement à une classe, pendant une
	// durée courte. Il ne s'agit pas d'une session : aucune autre route ne
	// l'accepte, et il est consommé dès qu'un rattachement réussit.
	JoinToken          string
	JoinTokenExpiresAt time.Time
}

// joinTokenValidity borne la durée de vie du jeton de rattachement.
const joinTokenValidity = 15 * time.Minute

type CreateStudentAccount struct {
	writer StudentAccountWriter
	clock  horloge.Horloge
}

func NewCreateStudentAccount(writer StudentAccountWriter, clock horloge.Horloge) (*CreateStudentAccount, error) {
	if writer == nil {
		return nil, fmt.Errorf("le créateur de comptes élève est requis")
	}
	if clock == nil {
		return nil, fmt.Errorf("l'horloge est requise")
	}
	return &CreateStudentAccount{writer: writer, clock: clock}, nil
}

func (uc *CreateStudentAccount) Execute(ctx context.Context, registration StudentRegistration) (StudentAccount, error) {
	user, err := normalizeRegistration(registration)
	if err != nil {
		return StudentAccount{}, err
	}
	now := uc.clock.Maintenant().UTC()
	birthDate := registration.BirthDate.UTC()
	if birthDate.IsZero() || birthDate.After(now) {
		return StudentAccount{}, ErrInvalidStudentRegistration
	}
	age := ageAt(birthDate, now)
	if age < 6 || age > 99 {
		return StudentAccount{}, ErrInvalidStudentRegistration
	}
	birthDate = time.Date(birthDate.Year(), birthDate.Month(), birthDate.Day(), 0, 0, 0, 0, time.UTC)
	user.BirthDate = &birthDate
	user.TermsAcceptedAt = &now

	joinToken, joinTokenHash, err := domaine.GenerateJoinToken()
	if err != nil {
		return StudentAccount{}, fmt.Errorf("préparer le jeton de rattachement: %w", err)
	}
	joinTokenExpiresAt := now.Add(joinTokenValidity)
	accessToken, sessionTokenHash, err := newSessionToken()
	if err != nil {
		return StudentAccount{}, fmt.Errorf("générer le jeton de session élève: %w", err)
	}
	sessionExpiresAt := now.Add(studentSessionLifetime)

	userID, createdAt, jetonEnregistre, err := uc.writer.CreateStudentAccount(
		ctx,
		user,
		joinTokenHash,
		joinTokenExpiresAt,
		sessionTokenHash,
		sessionExpiresAt,
	)
	if err != nil {
		return StudentAccount{}, err
	}
	account := StudentAccount{
		UserID:             userID,
		CreatedAt:          createdAt,
		JoinTokenExpiresAt: joinTokenExpiresAt,
		AccessToken:        accessToken,
		ExpiresAt:          sessionExpiresAt,
	}
	if jetonEnregistre {
		account.JoinToken = joinToken
	}
	return account, nil
}

func normalizeRegistration(registration StudentRegistration) (domaine.User, error) {
	firstName := strings.TrimSpace(registration.FirstName)
	lastName := strings.TrimSpace(registration.LastName)
	if !validPersonName(firstName, 30) || !validPersonName(lastName, 40) {
		return domaine.User{}, ErrInvalidStudentRegistration
	}
	if !registration.TermsAccepted {
		return domaine.User{}, ErrInvalidStudentRegistration
	}
	if (registration.Phone == "") == (registration.Email == "") {
		return domaine.User{}, ErrInvalidStudentRegistration
	}
	gender := strings.ToLower(strings.TrimSpace(registration.Gender))
	if gender != "" && gender != "male" && gender != "female" {
		return domaine.User{}, ErrInvalidStudentRegistration
	}

	user := domaine.User{
		FirstName: firstName,
		LastName:  lastName,
	}
	if gender != "" {
		user.Gender = &gender
	}
	if registration.Phone != "" {
		if !validPhone(registration.Phone) {
			return domaine.User{}, ErrInvalidStudentRegistration
		}
		user.Phone = &registration.Phone
	} else {
		email := strings.ToLower(strings.TrimSpace(registration.Email))
		if !validEmail(email) {
			return domaine.User{}, ErrInvalidStudentRegistration
		}
		user.Email = &email
	}

	return user, nil
}

func validPersonName(value string, maxRunes int) bool {
	runes := []rune(value)
	if len(runes) < 2 || len(runes) > maxRunes {
		return false
	}
	for _, current := range runes {
		if unicode.IsLetter(current) || current == ' ' || current == '\'' || current == '-' || current == '’' {
			continue
		}
		return false
	}
	return true
}

func validPhone(value string) bool {
	if len(value) != 13 || !strings.HasPrefix(value, "+242") {
		return false
	}
	for _, digit := range value[4:] {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func validEmail(value string) bool {
	if len(value) == 0 || len(value) > 254 {
		return false
	}
	address, err := mail.ParseAddress(value)
	separator := strings.LastIndexByte(value, '@')
	return err == nil && address.Address == value && separator > 0 &&
		strings.Contains(value[separator+1:], ".")
}

func ageAt(birthDate, now time.Time) int {
	age := now.Year() - birthDate.Year()
	if now.Month() < birthDate.Month() || (now.Month() == birthDate.Month() && now.Day() < birthDate.Day()) {
		age--
	}
	return age
}
