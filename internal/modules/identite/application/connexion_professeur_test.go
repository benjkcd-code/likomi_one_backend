package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

func teacherLoginFixture(
	t *testing.T,
	repository *loginRepositoryStub,
) (*VerifyTeacherLoginCode, time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	service, err := NewVerifyTeacherLoginCode(repository, loginClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	return service, now
}

func TestTeacherLoginOuvreUneSession(t *testing.T) {
	repository := &loginRepositoryStub{
		teacherUserID: "a1b2c3d4-e5f6-4711-8910-111213141516",
		user: LoginUser{
			ID:         "a1b2c3d4-e5f6-4711-8910-111213141516",
			FirstName:  "Christian",
			LastName:   "Tsimba",
			Phone:      "+242057084427",
			Email:      "prof@example.test",
			Roles:      []string{"teacher"},
			SchoolID:   "b1b2c3d4-e5f6-4711-8910-111213141516",
			SchoolName: "Établissement de démonstration",
		},
	}
	service, now := teacherLoginFixture(t, repository)

	result, err := service.Execute(context.Background(), "057 084 427", " ew9s-n2cd ")
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if result.AccessToken == "" || result.User.FirstName != "Christian" {
		t.Fatalf("session inattendue: %+v", result)
	}
	if !result.ExpiresAt.Equal(now.Add(loginSessionLifetime)) {
		t.Fatalf("expiration = %s", result.ExpiresAt)
	}
	if repository.hash == "" || repository.hash == result.AccessToken {
		t.Fatal("le jeton doit être stocké sous forme d'empreinte")
	}
}

func TestTeacherLoginRefuseUnCodeInconnuOuMalForme(t *testing.T) {
	repository := &loginRepositoryStub{
		user: LoginUser{
			ID:    "a1b2c3d4-e5f6-4711-8910-111213141516",
			Phone: "+242057084427",
			Roles: []string{domaine.RoleTeacher.String()},
		},
		teacherCodeErr: ErrLoginCodeNotFound,
	}
	service, _ := teacherLoginFixture(t, repository)

	_, err := service.Execute(context.Background(), "+242057084427", "EW9S-N2CD")
	if !errors.Is(err, ErrInvalidLoginCode) {
		t.Fatalf("erreur = %v", err)
	}
	if repository.hash != "" {
		t.Fatal("aucune session n'aurait dû être créée")
	}
	for _, code := range []string{"", "ABC", "EW9S-N2C", "EW9S-N2C1"} {
		if _, err := service.Execute(context.Background(), "+242057084427", code); !errors.Is(err, ErrInvalidLoginCode) {
			t.Fatalf("code %q accepté: %v", code, err)
		}
		if repository.hash != "" {
			t.Fatalf("code %q aurait créé une session", code)
		}
	}
}

func TestTeacherLoginRequiresMatchingContact(t *testing.T) {
	repository := &loginRepositoryStub{
		teacherUserID: "a1b2c3d4-e5f6-4711-8910-111213141516",
		user: LoginUser{
			ID:    "a1b2c3d4-e5f6-4711-8910-111213141516",
			Phone: "+242057084427",
			Email: "Prof@Example.Test",
			Roles: []string{"teacher"},
		},
		findUserErr:     domaine.ErrUserNotFound,
		findUserContact: "+242057000000",
	}
	service, _ := teacherLoginFixture(t, repository)

	for _, test := range []struct {
		contact string
		wantErr error
	}{
		{contact: "057 084 427"},
		{contact: "prof@example.test"},
		{contact: "057000000", wantErr: ErrTeacherContactNotFound},
		{contact: "invalid", wantErr: ErrInvalidLoginContact},
	} {
		sessionHash := repository.hash
		_, err := service.Execute(context.Background(), test.contact, "EW9S-N2CD")
		if !errors.Is(err, test.wantErr) {
			t.Errorf("contact %q: erreur=%v, attendue=%v", test.contact, err, test.wantErr)
		}

		if test.wantErr != nil && repository.hash != sessionHash {
			t.Errorf("contact %q n'aurait pas dû ouvrir de session", test.contact)
		}
	}
}

func TestTeacherLoginDistinguishContactAndCodeErrors(t *testing.T) {
	for _, test := range []struct {
		name       string
		repository *loginRepositoryStub
		wantErr    error
	}{
		{
			name: "contact inconnu",
			repository: &loginRepositoryStub{
				findUserErr: domaine.ErrUserNotFound,
			},
			wantErr: ErrTeacherContactNotFound,
		},
		{
			name: "code inconnu",
			repository: &loginRepositoryStub{
				user: LoginUser{
					ID:    "a1b2c3d4-e5f6-4711-8910-111213141516",
					Phone: "+242057084427",
					Roles: []string{domaine.RoleTeacher.String()},
				},
				teacherCodeErr: ErrLoginCodeNotFound,
			},
			wantErr: ErrInvalidLoginCode,
		},
		{
			name: "code expiré",
			repository: &loginRepositoryStub{
				user: LoginUser{
					ID:    "a1b2c3d4-e5f6-4711-8910-111213141516",
					Phone: "+242057084427",
					Roles: []string{domaine.RoleTeacher.String()},
				},
				teacherCodeErr: ErrLoginCodeExpired,
			},
			wantErr: ErrInvalidLoginCode,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, _ := teacherLoginFixture(t, test.repository)
			_, err := service.Execute(context.Background(), "+242057084427", "EW9S-N2CD")
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("erreur = %v, attendue = %v", err, test.wantErr)
			}
			if test.repository.hash != "" {
				t.Fatal("aucune session n'aurait dû être créée")
			}
		})
	}
}

func TestTeacherLoginRefuseUnCompteSansRoleProfesseurCommeContactIntrouvable(t *testing.T) {
	repository := &loginRepositoryStub{
		teacherUserID: "a1b2c3d4-e5f6-4711-8910-111213141516",
		user: LoginUser{
			ID:    "a1b2c3d4-e5f6-4711-8910-111213141516",
			Phone: "+242057084427",
			Roles: []string{"student"},
		},
	}
	service, _ := teacherLoginFixture(t, repository)

	_, err := service.Execute(context.Background(), "+242057084427", "EW9S-N2CD")
	if !errors.Is(err, ErrTeacherContactNotFound) {
		t.Fatalf("erreur = %v", err)
	}
	if repository.hash != "" {
		t.Fatal("aucune session n'aurait dû être créée")
	}
}

func TestTeacherLoginAccepteUnCodePermanentPlusieursFois(t *testing.T) {
	repository := &loginRepositoryStub{
		teacherUserID: "a1b2c3d4-e5f6-4711-8910-111213141516",
		user: LoginUser{
			ID:    "a1b2c3d4-e5f6-4711-8910-111213141516",
			Phone: "+242057084427",
			Roles: []string{domaine.RoleTeacher.String()},
		},
	}
	service, _ := teacherLoginFixture(t, repository)

	for attempt := 0; attempt < 2; attempt++ {
		if _, err := service.Execute(context.Background(), "+242057084427", "EW9S-N2CD"); err != nil {
			t.Fatalf("usage permanent %d refusé: %v", attempt+1, err)
		}
	}
}
