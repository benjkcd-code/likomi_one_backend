package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type adminCatalogStub struct {
	schools  []AdminSchool
	school   AdminSchool
	err      error
	teachers []AdminTeacher
}

func (s *adminCatalogStub) ListSchools(context.Context) ([]AdminSchool, error) {
	return s.schools, s.err
}

func (s *adminCatalogStub) FindSchool(context.Context, string) (AdminSchool, error) {
	if s.err != nil {
		return AdminSchool{}, s.err
	}
	return s.school, nil
}

func (s *adminCatalogStub) ListTeachers(context.Context) ([]AdminTeacher, error) {
	return s.teachers, s.err
}

type adminRegistrationWriterStub struct {
	hash      string
	schoolID  string
	expiresAt time.Time
	calls     int
	err       error
}

func (s *adminRegistrationWriterStub) CreateTeacherRegistrationCode(
	_ context.Context,
	hash string,
	schoolID string,
	expiresAt time.Time,
) error {
	s.calls++
	s.hash = hash
	s.schoolID = schoolID
	s.expiresAt = expiresAt
	return s.err
}

type adminLoginWriterStub struct {
	userID    string
	hash      string
	expiresAt time.Time
	calls     int
	err       error
}

func (s *adminLoginWriterStub) CreateTeacherLoginCode(
	_ context.Context,
	userID string,
	hash string,
	expiresAt time.Time,
) error {
	s.calls++
	s.userID = userID
	s.hash = hash
	s.expiresAt = expiresAt
	return s.err
}

const adminTestSchoolID = "b1b2c3d4-e5f6-4711-8910-111213141516"

func adminFixedClock() loginClock {
	return loginClock{now: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)}
}

func TestGenerateTeacherRegistrationCode(t *testing.T) {
	catalog := &adminCatalogStub{school: AdminSchool{ID: adminTestSchoolID, Name: "École test"}}
	writer := &adminRegistrationWriterStub{}
	service, err := NewGenerateTeacherRegistrationCode(catalog, writer, adminFixedClock())
	if err != nil {
		t.Fatal(err)
	}

	generated, err := service.Execute(context.Background(), adminTestSchoolID, 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(generated.Code) != 9 || generated.Code[4] != '-' {
		t.Fatalf("code inattendu: %q", generated.Code)
	}
	if writer.calls != 1 || writer.schoolID != adminTestSchoolID {
		t.Fatalf("écriture inattendue: %+v", writer)
	}
	if len(writer.hash) != 64 {
		t.Fatalf("empreinte SHA-256 attendue, reçu %q", writer.hash)
	}
	attendu := adminFixedClock().now.Add(defaultRegistrationCodeDays * 24 * time.Hour)
	if !generated.ExpiresAt.Equal(attendu) {
		t.Fatalf("expiration attendue %s, reçue %s", attendu, generated.ExpiresAt)
	}
	if generated.School == nil || generated.School.Name != "École test" {
		t.Fatalf("établissement attendu dans la réponse: %+v", generated.School)
	}
}

func TestGenerateTeacherRegistrationCodeRefuseInvalides(t *testing.T) {
	cas := []struct {
		nom      string
		schoolID string
		jours    int
		attendu  error
	}{
		{nom: "identifiant non UUID", schoolID: "abc", jours: 30, attendu: ErrInvalidAdminCodeRequest},
		{nom: "durée nulle", schoolID: adminTestSchoolID, jours: -1, attendu: ErrInvalidAdminCodeRequest},
		{nom: "durée trop longue", schoolID: adminTestSchoolID, jours: maxAdminCodeDays + 1, attendu: ErrInvalidAdminCodeRequest},
	}
	for _, test := range cas {
		t.Run(test.nom, func(t *testing.T) {
			service, err := NewGenerateTeacherRegistrationCode(
				&adminCatalogStub{school: AdminSchool{ID: adminTestSchoolID}},
				&adminRegistrationWriterStub{},
				adminFixedClock(),
			)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Execute(context.Background(), test.schoolID, test.jours); !errors.Is(err, test.attendu) {
				t.Fatalf("erreur attendue %v, reçue %v", test.attendu, err)
			}
		})
	}
}

func TestGenerateTeacherRegistrationCodeSchoolIntrouvable(t *testing.T) {
	service, err := NewGenerateTeacherRegistrationCode(
		&adminCatalogStub{err: ErrAdminSchoolNotFound},
		&adminRegistrationWriterStub{},
		adminFixedClock(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), adminTestSchoolID, 30); !errors.Is(err, ErrAdminSchoolNotFound) {
		t.Fatalf("erreur attendue ErrAdminSchoolNotFound, reçue %v", err)
	}
}

func TestGenerateTeacherLoginCodeNormaliseLeContact(t *testing.T) {
	users := &loginRepositoryStub{user: LoginUser{
		ID:        "2e92646b-971f-4fc8-ac13-ab081f681634",
		FirstName: "Archange",
		LastName:  "MALONGA",
		Phone:     "+242057084427",
		Roles:     []string{domaine.RoleTeacher.String()},
	}}
	writer := &adminLoginWriterStub{}
	service, err := NewGenerateTeacherLoginCode(users, writer, adminFixedClock())
	if err != nil {
		t.Fatal(err)
	}

	generated, err := service.Execute(context.Background(), "057 084 427", "", 0)
	if err != nil {
		t.Fatal(err)
	}

	if writer.calls != 1 || writer.userID != users.user.ID {
		t.Fatalf("écriture inattendue: %+v", writer)
	}
	if len(writer.hash) != 64 {
		t.Fatalf("empreinte SHA-256 attendue, reçu %q", writer.hash)
	}
	if generated.Teacher == nil || generated.Teacher.LastName != "MALONGA" {
		t.Fatalf("professeur attendu dans la réponse: %+v", generated.Teacher)
	}
	attendu := adminFixedClock().now.Add(defaultLoginCodeDays * 24 * time.Hour)
	if !generated.ExpiresAt.Equal(attendu) {
		t.Fatalf("expiration attendue %s, reçue %s", attendu, generated.ExpiresAt)
	}
}

func TestGenerateTeacherLoginCodeRefuseNonProfesseur(t *testing.T) {
	users := &loginRepositoryStub{user: LoginUser{
		ID:    "2e92646b-971f-4fc8-ac13-ab081f681634",
		Roles: []string{domaine.RoleStudent.String()},
	}}
	service, err := NewGenerateTeacherLoginCode(users, &adminLoginWriterStub{}, adminFixedClock())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), "057084427", "", 30); !errors.Is(err, ErrAdminTeacherRoleRequired) {
		t.Fatalf("erreur attendue ErrAdminTeacherRoleRequired, reçue %v", err)
	}
}

func TestGenerateTeacherLoginCodeContactIntrouvable(t *testing.T) {
	users := &loginRepositoryStub{userErr: domaine.ErrUserNotFound}
	service, err := NewGenerateTeacherLoginCode(users, &adminLoginWriterStub{}, adminFixedClock())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), "057084427", "", 30); !errors.Is(err, ErrAdminTeacherNotFound) {
		t.Fatalf("erreur attendue ErrAdminTeacherNotFound, reçue %v", err)
	}
}
