package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type loginRepositoryStub struct {
	user       LoginUser
	userErr    error
	created    []LoginCode
	pending    LoginCode
	pendingErr error
	attempts   int
	blockTry   bool
	createErr  error
	consumed   bool
	session    time.Time
	sessionErr error
	hash       string

	teacherUserID   string
	teacherCodeErr  error
	findUserErr     error
	findUserContact string
}

func (s *loginRepositoryStub) FindLoginUser(_ context.Context, contact string) (LoginUser, error) {
	if s.findUserErr != nil && (s.findUserContact == "" || s.findUserContact == contact) {
		return LoginUser{}, s.findUserErr
	}
	if s.userErr != nil {
		return LoginUser{}, s.userErr
	}
	return s.user, nil
}

func (s *loginRepositoryStub) CreateLoginCode(_ context.Context, code LoginCode) (string, error) {
	if s.createErr != nil {
		return "", s.createErr
	}
	s.created = append(s.created, code)
	return "d1b2c3d4-e5f6-4711-8910-111213141516", nil
}

func (s *loginRepositoryStub) ActiveLoginCode(context.Context, string) (LoginCode, error) {
	if s.pendingErr != nil {
		return LoginCode{}, s.pendingErr
	}
	return s.pending, nil
}

func (s *loginRepositoryStub) IncrementLoginCodeAttempts(context.Context, string, int) (bool, error) {
	s.attempts++
	return !s.blockTry, nil
}

func (s *loginRepositoryStub) ConsumeLoginCode(context.Context, string) (bool, error) {
	return s.consumed, nil
}

func (s *loginRepositoryStub) CreateLoginSession(
	_ context.Context,
	_ domaine.UserID,
	tokenHash string,
	expiresAt time.Time,
) (time.Time, error) {
	s.hash = tokenHash
	if s.sessionErr != nil {
		return time.Time{}, s.sessionErr
	}
	if s.session.IsZero() {
		return expiresAt, nil
	}
	return s.session, nil
}

func (s *loginRepositoryStub) ConsumeTeacherLoginCode(
	context.Context,
	string,
) (string, error) {
	if s.teacherCodeErr != nil {
		return "", s.teacherCodeErr
	}
	return s.teacherUserID, nil
}

func (s *loginRepositoryStub) FindLoginUserByID(
	context.Context,
	string,
) (LoginUser, error) {
	if s.userErr != nil {
		return LoginUser{}, s.userErr
	}
	return s.user, nil
}

type loginSenderStub struct {
	contact string
	code    string
	calls   int
	err     error
}

func (s *loginSenderStub) Envoyer(_ context.Context, contact, code string) error {
	s.calls++
	s.contact = contact
	s.code = code
	return s.err
}

type loginClock struct{ now time.Time }

func (c loginClock) Maintenant() time.Time { return c.now }

func loginFixture(t *testing.T, repository *loginRepositoryStub, sender LoginCodeSender) (time.Time, *RequestLoginCode, *VerifyLoginCode) {
	t.Helper()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	settings := LoginCodeSettings{
		Length:      loginCodeLength,
		Lifetime:    loginCodeLifetime,
		MaxAttempts: loginCodeMaxAttempts,
		HashSecret:  []byte("0123456789abcdef0123456789abcdef"),
	}
	request, err := NewRequestLoginCode(repository, sender, loginClock{now: now}, settings)
	if err != nil {
		t.Fatal(err)
	}
	verify, err := NewVerifyLoginCode(repository, loginClock{now: now}, settings)
	if err != nil {
		t.Fatal(err)
	}
	return now, request, verify
}

func TestRequestLoginCodeEnvoieUnCodeAuCompteConnu(t *testing.T) {
	repository := &loginRepositoryStub{
		user: LoginUser{ID: "a1b2c3d4-e5f6-4711-8910-111213141516", FirstName: "Christian"},
	}
	sender := &loginSenderStub{}
	now, service, _ := loginFixture(t, repository, sender)

	if err := service.Execute(context.Background(), "060000004"); err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if sender.calls != 1 || len(repository.created) != 1 {
		t.Fatalf("envoi manquant: %+v %+v", sender, repository.created)
	}
	if sender.contact != "+242060000004" {
		t.Fatalf("contact normalisé = %q", sender.contact)
	}
	code := repository.created[0]
	if len(sender.code) != 6 {
		t.Fatalf("code non à 6 chiffres: %q", sender.code)
	}
	if code.CodeHash != hacherCode(sender.code, []byte("0123456789abcdef0123456789abcdef")) {
		t.Fatal("le code envoyé ne correspond pas à l'empreinte stockée")
	}
	if !code.ExpiresAt.Equal(now.Add(loginCodeLifetime)) {
		t.Fatalf("expiration = %s", code.ExpiresAt)
	}
}

func TestRequestLoginCodeNeReveillelePasUnCompteInconnu(t *testing.T) {
	repository := &loginRepositoryStub{userErr: domaine.ErrUserNotFound}
	sender := &loginSenderStub{}
	_, service, _ := loginFixture(t, repository, sender)

	if err := service.Execute(context.Background(), "060000004"); err != nil {
		t.Fatalf("un contact inconnu ne doit pas échouer: %v", err)
	}
	if sender.calls != 0 || len(repository.created) != 0 {
		t.Fatalf("rien ne devait être envoyé: %+v", sender)
	}
}

func TestRequestLoginCodeRefuseUneAdresseEmail(t *testing.T) {
	_, service, _ := loginFixture(t, &loginRepositoryStub{}, &loginSenderStub{})
	if err := service.Execute(context.Background(), "personne@example.com"); !errors.Is(err, ErrInvalidLoginContact) {
		t.Fatalf("une adresse e-mail ne doit pas être envoyée par SMS: %v", err)
	}
}

func TestRequestLoginCodeRefuseUnContactInvalide(t *testing.T) {
	repository := &loginRepositoryStub{}
	_, service, _ := loginFixture(t, repository, &loginSenderStub{})

	for _, contact := range []string{"", "123", "abc@", "+2420600000"} {
		if err := service.Execute(context.Background(), contact); !errors.Is(err, ErrInvalidLoginContact) {
			t.Fatalf("contact %q accepté: %v", contact, err)
		}
	}
}

func TestRequestLoginCodeSansLivraison(t *testing.T) {
	repository := &loginRepositoryStub{user: LoginUser{ID: "a1b2c3d4-e5f6-4711-8910-111213141516"}}
	_, service, _ := loginFixture(t, repository, nil)

	err := service.Execute(context.Background(), "060000004")
	if !errors.Is(err, ErrLoginCodeDelivery) {
		t.Fatalf("erreur = %v", err)
	}
}

func TestRequestLoginCodeRateLimitedDoesNotSend(t *testing.T) {
	repository := &loginRepositoryStub{
		user:      LoginUser{ID: "a1b2c3d4-e5f6-4711-8910-111213141516"},
		createErr: ErrLoginCodeRateLimited,
	}
	sender := &loginSenderStub{}
	_, service, _ := loginFixture(t, repository, sender)

	if err := service.Execute(context.Background(), "060000004"); !errors.Is(err, ErrLoginCodeRateLimited) {
		t.Fatalf("demande répétée acceptée: %v", err)
	}
	if sender.calls != 0 {
		t.Fatalf("un code limité ne doit pas être envoyé: %+v", sender)
	}
}

func TestRequestLoginCodeMapsProviderFailureToDeliveryUnavailable(t *testing.T) {
	repository := &loginRepositoryStub{
		user: LoginUser{ID: "a1b2c3d4-e5f6-4711-8910-111213141516"},
	}
	sender := &loginSenderStub{err: errors.New("provider timeout")}
	_, service, _ := loginFixture(t, repository, sender)

	if err := service.Execute(context.Background(), "060000004"); !errors.Is(err, ErrLoginCodeDelivery) {
		t.Fatalf("erreur fournisseur non mappée: %v", err)
	}
	if len(repository.created) != 1 {
		t.Fatalf("la demande OTP doit être persistée avant l'envoi: %+v", repository.created)
	}
}

func TestVerifyLoginCodeCreeUneSession(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	repository := &loginRepositoryStub{
		user: LoginUser{
			ID:         "a1b2c3d4-e5f6-4711-8910-111213141516",
			FirstName:  "Christian",
			LastName:   "Tsimba",
			Roles:      []string{"teacher"},
			SchoolID:   "b1b2c3d4-e5f6-4711-8910-111213141516",
			SchoolName: "Établissement de démonstration",
		},
		pending: LoginCode{
			ID:        "c1b2c3d4-e5f6-4711-8910-111213141516",
			CodeHash:  hacherCode("123456", []byte("0123456789abcdef0123456789abcdef")),
			ExpiresAt: now.Add(5 * time.Minute),
		},
		consumed: true,
	}
	_, _, service := loginFixture(t, repository, &loginSenderStub{})

	result, err := service.Execute(context.Background(), "060000004", " 123456 ")
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if result.AccessToken == "" || result.User.FirstName != "Christian" {
		t.Fatalf("session inattendue: %+v", result)
	}
	if result.User.SchoolName != "Établissement de démonstration" {
		t.Fatalf("établissement manquant: %+v", result.User)
	}
	if repository.hash == "" || repository.hash == result.AccessToken {
		t.Fatal("le jeton doit être stocké sous forme d'empreinte")
	}
	if !result.ExpiresAt.Equal(now.Add(loginSessionLifetime)) {
		t.Fatalf("expiration de session = %s", result.ExpiresAt)
	}
}

func TestVerifyLoginCodeRefuseUnMauvaisCodeEtCompteLesEssais(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	repository := &loginRepositoryStub{
		pending: LoginCode{
			ID:        "c1b2c3d4-e5f6-4711-8910-111213141516",
			CodeHash:  hacherCode("123456", []byte("0123456789abcdef0123456789abcdef")),
			ExpiresAt: now.Add(5 * time.Minute),
		},
		consumed: true,
	}
	_, _, service := loginFixture(t, repository, &loginSenderStub{})

	_, err := service.Execute(context.Background(), "060000004", "654321")
	if !errors.Is(err, ErrInvalidLoginCode) {
		t.Fatalf("erreur = %v", err)
	}
	if repository.attempts != 1 || repository.hash != "" {
		t.Fatalf("essai non compté: %+v", repository)
	}
}

func TestVerifyLoginCodeGereUnEssaiConcurrentAuPlafond(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	repository := &loginRepositoryStub{
		pending: LoginCode{
			ID:        "c1b2c3d4-e5f6-4711-8910-111213141516",
			CodeHash:  hacherCode("123456", []byte("0123456789abcdef0123456789abcdef")),
			ExpiresAt: now.Add(5 * time.Minute),
			Attempts:  loginCodeMaxAttempts - 1,
		},
		blockTry: true,
	}
	_, _, service := loginFixture(t, repository, &loginSenderStub{})
	if _, err := service.Execute(context.Background(), "060000004", "654321"); !errors.Is(err, ErrLoginCodeTooManyTries) {
		t.Fatalf("la limite d'essais concurrente n'a pas été appliquée: %v", err)
	}
}

func TestVerifyLoginCodeRefuseUnCodeDejaConsomme(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	repository := &loginRepositoryStub{
		pending: LoginCode{
			ID:        "c1b2c3d4-e5f6-4711-8910-111213141516",
			CodeHash:  hacherCode("123456", []byte("0123456789abcdef0123456789abcdef")),
			ExpiresAt: now.Add(5 * time.Minute),
		},
		consumed: false,
	}
	_, _, service := loginFixture(t, repository, &loginSenderStub{})
	if _, err := service.Execute(context.Background(), "060000004", "123456"); !errors.Is(err, ErrLoginCodeNotFound) {
		t.Fatalf("un code déjà consommé a été réutilisé: %v", err)
	}
}

func TestVerifyLoginCodeRefuseExpireEtTropDEssais(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	expired := &loginRepositoryStub{
		pending: LoginCode{
			ID:        "c1b2c3d4-e5f6-4711-8910-111213141516",
			CodeHash:  hacherCode("123456", []byte("0123456789abcdef0123456789abcdef")),
			ExpiresAt: now.Add(-time.Minute),
		},
	}
	_, _, service := loginFixture(t, expired, &loginSenderStub{})
	if _, err := service.Execute(context.Background(), "060000004", "123456"); !errors.Is(err, ErrLoginCodeExpired) {
		t.Fatalf("code expiré accepté: %v", err)
	}

	tooMany := &loginRepositoryStub{
		pending: LoginCode{
			ID:        "c1b2c3d4-e5f6-4711-8910-111213141516",
			CodeHash:  hacherCode("123456", []byte("0123456789abcdef0123456789abcdef")),
			ExpiresAt: now.Add(5 * time.Minute),
			Attempts:  loginCodeMaxAttempts,
		},
	}
	_, _, service = loginFixture(t, tooMany, &loginSenderStub{})
	if _, err := service.Execute(context.Background(), "060000004", "123456"); !errors.Is(err, ErrLoginCodeTooManyTries) {
		t.Fatalf("trop d'essais accepté: %v", err)
	}
}

func TestVerifyLoginCodeRefuseUnCodeMalForme(t *testing.T) {
	_, _, service := loginFixture(t, &loginRepositoryStub{}, &loginSenderStub{})
	for _, code := range []string{"", "12345", "1234567", "abcdef"} {
		if _, err := service.Execute(context.Background(), "060000004", code); !errors.Is(err, ErrInvalidLoginCode) {
			t.Fatalf("code %q accepté: %v", code, err)
		}
	}
}

func TestNormaliserContact(t *testing.T) {
	cas := map[string]string{
		"060000004":         "+242060000004",
		"06 00 00 004":      "+242060000004",
		"242060000004":      "+242060000004",
		"+242060000004":     "+242060000004",
		"00242 069 611 047": "+242069611047",
		"+12025550123":      "+12025550123",
		"Christian@X.com":   "christian@x.com",
	}
	for entree, attendu := range cas {
		obtenu, err := normaliserContact(entree)
		if err != nil || obtenu != attendu {
			t.Fatalf("%q → %q (%v), attendu %q", entree, obtenu, err, attendu)
		}
		for _, entree := range []string{"+2420600000", "+2420600000000", "123", "+0123456789"} {
			if _, err := normaliserContact(entree); !errors.Is(err, ErrInvalidLoginContact) {
				t.Fatalf("numéro invalide %q accepté: %v", entree, err)
			}
		}
	}
}
