package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherSchoolRepositoryStub struct {
	userID    domaine.UserID
	codeHash  string
	added     TeacherSchool
	schools   []TeacherSchool
	err       error
	addCalls  int
	listCalls int
}

func (s *teacherSchoolRepositoryStub) AddTeacherSchool(
	_ context.Context,
	userID domaine.UserID,
	codeHash string,
) (TeacherSchool, error) {
	s.addCalls++
	s.userID = userID
	s.codeHash = codeHash
	return s.added, s.err
}

func (s *teacherSchoolRepositoryStub) ListTeacherSchools(
	_ context.Context,
	userID domaine.UserID,
) ([]TeacherSchool, error) {
	s.listCalls++
	s.userID = userID
	return s.schools, s.err
}

func TestAddTeacherSchoolValidatesTeacherAndHashesCode(t *testing.T) {
	const userID = "a1b2c3d4-e5f6-4711-8910-111213141516"
	repository := &teacherSchoolRepositoryStub{
		added: TeacherSchool{ID: "school-id", Name: "Lycée test"},
	}
	service, err := NewAddTeacherSchool(repository)
	if err != nil {
		t.Fatal(err)
	}

	school, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(userID, domaine.RoleTeacher),
		"abcd-efgh",
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	expectedHash, err := domaine.HashTeacherCode("ABCD-EFGH")
	if err != nil {
		t.Fatal(err)
	}
	if school != repository.added || repository.addCalls != 1 ||
		repository.userID.String() != userID || repository.codeHash != expectedHash {
		t.Fatalf("association ou empreinte inattendue: school=%+v repository=%+v", school, repository)
	}
}

func TestAddTeacherSchoolRejectsInvalidCodeAndNonTeacher(t *testing.T) {
	for _, test := range []struct {
		name      string
		principal Principal
		code      string
		wantErr   error
	}{
		{
			name: "code invalide",
			principal: authenticatedPrincipal(
				"a1b2c3d4-e5f6-4711-8910-111213141516",
				domaine.RoleTeacher,
			),
			code:    "bad",
			wantErr: ErrInvalidTeacherCode,
		},
		{
			name: "rôle non professeur",
			principal: authenticatedPrincipal(
				"a1b2c3d4-e5f6-4711-8910-111213141516",
				domaine.RoleStudent,
			),
			code:    "ABCD-EFGH",
			wantErr: ErrTeacherRoleRequired,
		},
		{
			name:      "non authentifié",
			principal: Principal{},
			code:      "ABCD-EFGH",
			wantErr:   ErrUnauthenticated,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &teacherSchoolRepositoryStub{}
			service, err := NewAddTeacherSchool(repository)
			if err != nil {
				t.Fatal(err)
			}
			_, err = service.Execute(context.Background(), test.principal, test.code)
			if !errors.Is(err, test.wantErr) || repository.addCalls != 0 {
				t.Fatalf("erreur=%v appels=%d; attendu %v sans écriture", err, repository.addCalls, test.wantErr)
			}
		})
	}
}

func TestAddTeacherSchoolPropagatesExistingSchoolConflict(t *testing.T) {
	repository := &teacherSchoolRepositoryStub{err: ErrTeacherSchoolAlreadyAssigned}
	service, err := NewAddTeacherSchool(repository)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(
			"a1b2c3d4-e5f6-4711-8910-111213141516",
			domaine.RoleTeacher,
		),
		"ABCD-EFGH",
	)
	if !errors.Is(err, ErrTeacherSchoolAlreadyAssigned) {
		t.Fatalf("erreur = %v, attendu ErrTeacherSchoolAlreadyAssigned", err)
	}
}

func TestListTeacherSchoolsReturnsAnEmptyList(t *testing.T) {
	repository := &teacherSchoolRepositoryStub{}
	service, err := NewListTeacherSchools(repository)
	if err != nil {
		t.Fatal(err)
	}

	schools, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(
			"a1b2c3d4-e5f6-4711-8910-111213141516",
			domaine.RoleTeacher,
		),
	)
	if err != nil || schools == nil || repository.listCalls != 1 {
		t.Fatalf("écoles=%v erreur=%v appels=%d", schools, err, repository.listCalls)
	}
}
