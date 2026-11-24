package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherAccountWriterStub struct {
	user       domaine.User
	codeHash   string
	tokenHash  string
	expiresAt  time.Time
	userID     domaine.UserID
	schoolID   string
	schoolName string
	createdAt  time.Time
	err        error
	calls      int
}

func (s *teacherAccountWriterStub) CreateTeacherAccount(_ context.Context, user domaine.User, codeHash, tokenHash string, expiresAt time.Time) (domaine.UserID, string, string, time.Time, error) {
	s.calls++
	s.user = user
	s.codeHash = codeHash
	s.tokenHash = tokenHash
	s.expiresAt = expiresAt
	return s.userID, s.schoolID, s.schoolName, s.createdAt, s.err
}

func TestCreateTeacherAccountValidatesAndHashesCode(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	writer := &teacherAccountWriterStub{
		userID:     domaine.UserID(createdStudentID),
		schoolID:   "b1b2c3d4-e5f6-4711-8910-111213141516",
		schoolName: "Établissement test",
		createdAt:  now,
	}
	service, err := NewCreateTeacherAccount(writer, accountCreationClock{now: now})
	if err != nil {
		t.Fatal(err)
	}

	account, err := service.Execute(context.Background(), TeacherRegistration{
		StudentRegistration: StudentRegistration{
			FirstName: "Ada", LastName: "Lovelace", Email: "ADA@example.test",
			BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
		},
		TeacherCode: "abcd-efgh",
	})
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	expectedHash, err := domaine.HashTeacherCode("ABCDEFGH")
	if err != nil {
		t.Fatal(err)
	}
	if account.UserID.String() != createdStudentID ||
		account.SchoolID != writer.schoolID ||
		account.SchoolName != writer.schoolName ||
		account.AccessToken == "" {
		t.Fatalf("compte professeur inattendu: %+v", account)
	}
	if writer.calls != 1 || writer.codeHash != expectedHash || len(writer.tokenHash) != 64 ||
		!writer.expiresAt.Equal(now.Add(teacherSessionLifetime)) ||
		writer.user.Email == nil || *writer.user.Email != "ada@example.test" {
		t.Fatalf("inscription transmise incorrectement: %+v", writer)
	}
}

func TestCreateTeacherAccountRejectsInvalidCodeAndMinorBeforePersistence(t *testing.T) {
	now := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name         string
		registration TeacherRegistration
		expected     error
	}{
		{
			name: "code mal formé",
			registration: TeacherRegistration{
				StudentRegistration: StudentRegistration{
					FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
					BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
				},
				TeacherCode: "NOT-A-VALID-CODE",
			},
			expected: ErrInvalidTeacherCode,
		},
		{
			name: "professeur mineur",
			registration: TeacherRegistration{
				StudentRegistration: StudentRegistration{
					FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
					BirthDate: time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
				},
				TeacherCode: "ABCD-EFGH",
			},
			expected: ErrInvalidStudentRegistration,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			writer := &teacherAccountWriterStub{}
			service, err := NewCreateTeacherAccount(writer, accountCreationClock{now: now})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Execute(context.Background(), test.registration); !errors.Is(err, test.expected) {
				t.Fatalf("erreur = %v, attendu %v", err, test.expected)
			}
			if writer.calls != 0 {
				t.Fatal("une inscription invalide ne doit pas atteindre le repository")
			}
		})
	}
}

func TestCreateTeacherAccountPropagatesInvalidCodeAndContactConflict(t *testing.T) {
	for _, expected := range []error{ErrInvalidTeacherCode, ErrAccountContactConflict} {
		writer := &teacherAccountWriterStub{err: expected}
		service, err := NewCreateTeacherAccount(writer, accountCreationClock{
			now: time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = service.Execute(context.Background(), TeacherRegistration{
			StudentRegistration: StudentRegistration{
				FirstName: "Ada", LastName: "Lovelace", Phone: "+242060000001",
				BirthDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), TermsAccepted: true,
			},
			TeacherCode: "ABCD-EFGH",
		})
		if !errors.Is(err, expected) {
			t.Fatalf("erreur = %v, attendu %v", err, expected)
		}
	}
}
