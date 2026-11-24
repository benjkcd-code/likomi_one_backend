package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const createdStudentID = "a1b2c3d4-e5f6-4711-8910-111213141516"

type studentAccountWriterStub struct {
	user               domaine.User
	userID             domaine.UserID
	createdAt          time.Time
	err                error
	calls              int
	joinTokenHash      string
	joinTokenExpiresAt time.Time
	sessionTokenHash   string
	sessionExpiresAt   time.Time
	jetonRefuse        bool
}

func (s *studentAccountWriterStub) CreateStudentAccount(
	_ context.Context,
	user domaine.User,
	joinTokenHash string,
	joinTokenExpiresAt time.Time,
	sessionTokenHash string,
	sessionExpiresAt time.Time,
) (domaine.UserID, time.Time, bool, error) {
	s.calls++
	s.user = user
	s.joinTokenHash = joinTokenHash
	s.joinTokenExpiresAt = joinTokenExpiresAt
	s.sessionTokenHash = sessionTokenHash
	s.sessionExpiresAt = sessionExpiresAt
	return s.userID, s.createdAt, !s.jetonRefuse, s.err
}

type accountCreationClock struct{ now time.Time }

func (c accountCreationClock) Maintenant() time.Time { return c.now }

func TestCreateStudentAccountNormalizesAndPersistsAcceptedRegistration(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	createdAt := now.UTC()
	writer := &studentAccountWriterStub{
		userID:    domaine.UserID(createdStudentID),
		createdAt: createdAt,
	}
	service, err := NewCreateStudentAccount(writer, accountCreationClock{now: now})
	if err != nil {
		t.Fatal(err)
	}

	account, err := service.Execute(context.Background(), StudentRegistration{
		FirstName:     " Ada ",
		LastName:      "Lovelace",
		Email:         "ADA@example.test",
		Gender:        " FEMALE ",
		BirthDate:     time.Date(2000, 12, 1, 0, 0, 0, 0, time.UTC),
		TermsAccepted: true,
	})
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if account.UserID.String() != createdStudentID ||
		!account.CreatedAt.Equal(createdAt) ||
		account.AccessToken == "" ||
		!account.ExpiresAt.Equal(now.UTC().Add(studentSessionLifetime)) {
		t.Fatalf("compte inattendu: %+v", account)
	}
	if writer.calls != 1 || writer.user.FirstName != "Ada" || writer.user.LastName != "Lovelace" {
		t.Fatalf("données transmises au repository incorrectes: %+v", writer.user)
	}
	if writer.user.Email == nil || *writer.user.Email != "ada@example.test" || writer.user.Phone != nil {
		t.Fatalf("coordonnée non normalisée ou ambiguë: %+v", writer.user)
	}
	if writer.user.Gender == nil || *writer.user.Gender != "female" {
		t.Fatalf("genre élève non normalisé: %+v", writer.user.Gender)
	}
	if writer.user.TermsAcceptedAt == nil || !writer.user.TermsAcceptedAt.Equal(now.UTC()) {
		t.Fatal("l'acceptation doit être horodatée côté serveur")
	}
	if len(writer.sessionTokenHash) != 64 ||
		!writer.sessionExpiresAt.Equal(account.ExpiresAt) {
		t.Fatalf("la session élève doit être créée à l'inscription: %+v", writer)
	}
	if writer.user.BirthDate == nil || writer.user.BirthDate.Hour() != 0 || writer.user.BirthDate.Location() != time.UTC {
		t.Fatal("la date de naissance doit être enregistrée comme une date UTC sans heure")
	}
}

func TestCreateStudentAccountRejectsInvalidInputBeforePersistence(t *testing.T) {
	now := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name         string
		registration StudentRegistration
	}{
		{
			name: "acceptation des conditions absente",
			registration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
				BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name: "plusieurs coordonnées",
			registration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001", Email: "ada@example.test",
				BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
		},
		{
			name: "téléphone invalide",
			registration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Phone: "+33123456789",
				BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
		},
		{
			name: "email invalide",
			registration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Email: "not-an-email",
				BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
		},
		{
			name: "âge hors limites",
			registration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
				BirthDate: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
		},
		{
			name: "nom invalide",
			registration: StudentRegistration{
				FirstName: "A", LastName: "Lovelace", Phone: "+242060000001",
				BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
		},
		{
			name: "sexe invalide",
			registration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
				Gender: "other", BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			writer := &studentAccountWriterStub{}
			service, err := NewCreateStudentAccount(writer, accountCreationClock{now: now})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Execute(context.Background(), test.registration); !errors.Is(err, ErrInvalidStudentRegistration) {
				t.Fatalf("erreur = %v, attendu ErrInvalidStudentRegistration", err)
			}
			if writer.calls != 0 {
				t.Fatal("les données invalides ne doivent pas atteindre le repository")
			}
		})
	}
}

func TestCreateStudentAccountPropagatesContactConflict(t *testing.T) {
	writer := &studentAccountWriterStub{err: ErrAccountContactConflict}
	service, err := NewCreateStudentAccount(writer, accountCreationClock{
		now: time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(context.Background(), StudentRegistration{
		FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
		BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
	})
	if !errors.Is(err, ErrAccountContactConflict) {
		t.Fatalf("erreur = %v, attendu ErrAccountContactConflict", err)
	}
}
