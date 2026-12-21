package application

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidLoginContact    = errors.New("le numéro de téléphone est invalide")
	ErrInvalidLoginCode       = errors.New("le code est invalide")
	ErrTeacherContactNotFound = errors.New("aucun compte professeur pour ce contact")
	ErrLoginCodeExpired       = errors.New("le code a expiré")
	ErrLoginCodeNotFound      = errors.New("aucun code en attente pour ce contact")
	ErrLoginCodeTooManyTries  = errors.New("trop d'essais sur ce code")
	ErrLoginCodeDelivery      = errors.New("l'envoi du code n'est pas configuré")
	ErrLoginCodeRateLimited   = errors.New("trop de demandes de code pour ce contact")
)

const (
	loginCodeLength      = 6
	loginCodeLifetime    = 5 * time.Minute
	loginCodeMaxAttempts = 5
	loginSessionLifetime = 7 * 24 * time.Hour
)

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// LoginUser est le compte retrouvé par son numéro ou son mail.
type LoginUser struct {
	ID         string
	FirstName  string
	LastName   string
	Phone      string
	Email      string
	BirthDate  string
	Roles      []string
	SchoolID   string
	SchoolName string
}

type LoginCode struct {
	ID        string
	UserID    string
	Contact   string
	CodeHash  string
	ExpiresAt time.Time
	Attempts  int
}

type LoginCodeSettings struct {
	Length      int
	Lifetime    time.Duration
	MaxAttempts int
	HashSecret  []byte
}

type LoginRepository interface {
	FindLoginUser(context.Context, string) (LoginUser, error)
	FindLoginUserByID(context.Context, string) (LoginUser, error)
	CreateLoginCode(context.Context, LoginCode) (string, error)
	ActiveLoginCode(context.Context, string) (LoginCode, error)
	IncrementLoginCodeAttempts(context.Context, string, int) (bool, error)
	ConsumeLoginCode(context.Context, string) (bool, error)
	ConsumeTeacherLoginCode(context.Context, string) (string, error)
	CreateLoginSession(context.Context, domaine.UserID, string, time.Time) (time.Time, error)
}

// LoginCodeSender livre un code de connexion par SMS.
type LoginCodeSender interface {
	Envoyer(ctx context.Context, contact, code string) error
}

// LoginResult décrit la session créée après validation du code.
type LoginResult struct {
	AccessToken string
	ExpiresAt   time.Time
	User        LoginUser
}

type RequestLoginCode struct {
	repository LoginRepository
	sender     LoginCodeSender
	clock      horloge.Horloge
	settings   LoginCodeSettings
}

func NewRequestLoginCode(
	repository LoginRepository,
	sender LoginCodeSender,
	clock horloge.Horloge,
	settings LoginCodeSettings,
) (*RequestLoginCode, error) {
	if repository == nil {
		return nil, errors.New("le repository de connexion est requis")
	}
	if clock == nil {
		return nil, errors.New("l'horloge est requise")
	}
	if err := settings.Valider(); err != nil {
		return nil, err
	}
	return &RequestLoginCode{repository: repository, sender: sender, clock: clock, settings: settings}, nil
}

// Execute enregistre un code à 6 chiffres et le fait envoyer.
// Le résultat ne dit jamais si le contact existe : seul l'envoi change.
func (uc *RequestLoginCode) Execute(ctx context.Context, contact string) error {
	contact, err := normaliserContact(contact)
	if err != nil {
		return err
	}
	if strings.Contains(contact, "@") {
		return ErrInvalidLoginContact
	}
	user, err := uc.repository.FindLoginUser(ctx, contact)
	if errors.Is(err, domaine.ErrUserNotFound) {
		// Réponse identique à un compte existant, sans révéler l'absence.
		return nil
	}
	if err != nil {
		return err
	}
	if uc.sender == nil || len(uc.settings.HashSecret) < 32 {
		return ErrLoginCodeDelivery
	}

	code, err := codeAleatoire(uc.settings.Length)
	if err != nil {
		return fmt.Errorf("générer le code de connexion: %w", err)
	}
	expires := uc.clock.Maintenant().UTC().Add(uc.settings.Lifetime)
	if _, err := uc.repository.CreateLoginCode(ctx, LoginCode{
		UserID:    user.ID,
		Contact:   contact,
		CodeHash:  hacherCode(code, uc.settings.HashSecret),
		ExpiresAt: expires,
	}); err != nil {
		return err
	}
	if err := uc.sender.Envoyer(ctx, contact, code); err != nil {
		return fmt.Errorf("%w: %v", ErrLoginCodeDelivery, err)
	}
	return nil
}

type VerifyLoginCode struct {
	repository LoginRepository
	clock      horloge.Horloge
	settings   LoginCodeSettings
}

func NewVerifyLoginCode(
	repository LoginRepository,
	clock horloge.Horloge,
	settings LoginCodeSettings,
) (*VerifyLoginCode, error) {
	if repository == nil {
		return nil, errors.New("le repository de connexion est requis")
	}
	if clock == nil {
		return nil, errors.New("l'horloge est requise")
	}
	if err := settings.Valider(); err != nil {
		return nil, err
	}
	return &VerifyLoginCode{repository: repository, clock: clock, settings: settings}, nil
}

func (uc *VerifyLoginCode) Execute(ctx context.Context, contact, code string) (LoginResult, error) {
	if len(uc.settings.HashSecret) < 32 {
		return LoginResult{}, ErrLoginCodeDelivery
	}
	contact, err := normaliserContact(contact)
	if err != nil {
		return LoginResult{}, err
	}
	if strings.Contains(contact, "@") {
		return LoginResult{}, ErrInvalidLoginContact
	}
	code = strings.TrimSpace(code)
	if len(code) != uc.settings.Length || !seulementChiffres(code) {
		return LoginResult{}, ErrInvalidLoginCode
	}

	pending, err := uc.repository.ActiveLoginCode(ctx, contact)
	if errors.Is(err, domaine.ErrUserNotFound) {
		return LoginResult{}, ErrLoginCodeNotFound
	}
	if err != nil {
		return LoginResult{}, err
	}
	if pending.ID == "" {
		return LoginResult{}, ErrLoginCodeNotFound
	}
	now := uc.clock.Maintenant().UTC()
	if !pending.ExpiresAt.After(now) {
		return LoginResult{}, ErrLoginCodeExpired
	}
	if pending.Attempts >= uc.settings.MaxAttempts {
		return LoginResult{}, ErrLoginCodeTooManyTries
	}
	if !hmac.Equal([]byte(pending.CodeHash), []byte(hacherCode(code, uc.settings.HashSecret))) {
		incremented, err := uc.repository.IncrementLoginCodeAttempts(
			ctx,
			pending.ID,
			uc.settings.MaxAttempts,
		)
		if err != nil {
			return LoginResult{}, err
		}
		if !incremented {
			return LoginResult{}, ErrLoginCodeTooManyTries
		}
		return LoginResult{}, ErrInvalidLoginCode
	}

	consumed, err := uc.repository.ConsumeLoginCode(ctx, pending.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if !consumed {
		if !pending.ExpiresAt.After(uc.clock.Maintenant().UTC()) {
			return LoginResult{}, ErrLoginCodeExpired
		}
		return LoginResult{}, ErrLoginCodeNotFound
	}

	user, err := uc.repository.FindLoginUser(ctx, contact)
	if errors.Is(err, domaine.ErrUserNotFound) {
		return LoginResult{}, ErrLoginCodeNotFound
	}
	if err != nil {
		return LoginResult{}, err
	}

	accessToken, tokenHash, err := nouveauJetonSession()
	if err != nil {
		return LoginResult{}, fmt.Errorf("générer le jeton de session: %w", err)
	}
	expires := now.Add(loginSessionLifetime)
	created, err := uc.repository.CreateLoginSession(
		ctx,
		domaine.UserID(user.ID),
		tokenHash,
		expires,
	)
	if err != nil {
		return LoginResult{}, err
	}
	if !created.IsZero() {
		expires = created
	}
	return LoginResult{AccessToken: accessToken, ExpiresAt: expires, User: user}, nil
}

// normaliserContact convertit les numéros locaux congolais en E.164 et
// conserve les numéros internationaux valides.
func normaliserContact(contact string) (string, error) {
	contact = strings.TrimSpace(contact)
	if contact == "" {
		return "", ErrInvalidLoginContact
	}
	if strings.Contains(contact, "@") {
		contact = strings.ToLower(contact)
		if !emailPattern.MatchString(contact) {
			return "", ErrInvalidLoginContact
		}
		return contact, nil
	}

	digits := strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "").Replace(contact)
	switch {
	case strings.HasPrefix(digits, "00"):
		digits = "+" + strings.TrimPrefix(digits, "00")
	case strings.HasPrefix(digits, "+"):
	case strings.HasPrefix(digits, "242"):
		digits = "+" + digits
	case len(digits) == 9:
		digits = "+242" + digits
	}
	if !phonePattern.MatchString(digits) {
		return "", ErrInvalidLoginContact
	}
	if strings.HasPrefix(digits, "+242") && len(digits) != len("+242")+9 {
		return "", ErrInvalidLoginContact
	}
	return digits, nil
}

func seulementChiffres(value string) bool {
	for _, caractere := range value {
		if caractere < '0' || caractere > '9' {
			return false
		}
	}
	return true
}

// codeAleatoire tire un code à 6 chiffres avec un générateur cryptographique.
func codeAleatoire(length int) (string, error) {
	max := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(length)), nil)
	value, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", length, value.Int64()), nil
}

func hacherCode(code string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s LoginCodeSettings) Valider() error {
	if s.Length != loginCodeLength {
		return fmt.Errorf("la longueur du code de connexion doit être %d", loginCodeLength)
	}
	if s.Lifetime != loginCodeLifetime {
		return fmt.Errorf("la durée du code de connexion doit être de %s", loginCodeLifetime)
	}
	if s.MaxAttempts < 1 || s.MaxAttempts > loginCodeMaxAttempts {
		return fmt.Errorf("le nombre de tentatives doit être compris entre 1 et %d", loginCodeMaxAttempts)
	}
	return nil
}

func nouveauJetonSession() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(hash[:]), nil
}
