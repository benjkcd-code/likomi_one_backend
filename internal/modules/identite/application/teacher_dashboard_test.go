package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherDashboardReaderStub struct {
	userID domaine.UserID
	day    time.Time
	data   TeacherDashboardData
	err    error
	calls  int
}

func (s *teacherDashboardReaderStub) ReadTeacherDashboard(
	_ context.Context,
	userID domaine.UserID,
	day time.Time,
) (TeacherDashboardData, error) {
	s.calls++
	s.userID = userID
	s.day = day
	return s.data, s.err
}

func TestGetTeacherDashboardReadsOnlyAuthenticatedTeacher(t *testing.T) {
	day := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	reader := &teacherDashboardReaderStub{
		data: TeacherDashboardData{
			Classes: []TeacherDashboardClass{{ID: "class-id", Name: "1ère C"}},
			Lessons: []TeacherDashboardLesson{},
		},
	}
	service, err := NewGetTeacherDashboard(reader)
	if err != nil {
		t.Fatal(err)
	}

	data, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		day,
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if reader.calls != 1 || reader.userID.String() != testUserID || !reader.day.Equal(day) {
		t.Fatalf("lecture inattendue: %+v", reader)
	}
	if len(data.Classes) != 1 || data.Classes[0].Name != "1ère C" {
		t.Fatalf("données de tableau de bord inattendues: %+v", data)
	}
}

func TestGetTeacherDashboardRefusesNonTeacherWithoutReading(t *testing.T) {
	reader := &teacherDashboardReaderStub{}
	service, err := NewGetTeacherDashboard(reader)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		time.Now(),
	)
	if !errors.Is(err, ErrTeacherRoleRequired) || reader.calls != 0 {
		t.Fatalf("erreur=%v appels=%d; rôle professeur requis sans lecture", err, reader.calls)
	}
}

func TestGetTeacherDashboardReturnsEmptyListsInsteadOfNull(t *testing.T) {
	reader := &teacherDashboardReaderStub{}
	service, err := NewGetTeacherDashboard(reader)
	if err != nil {
		t.Fatal(err)
	}

	data, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		time.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if data.Classes == nil || data.Lessons == nil || data.SyllabusItems == nil {
		t.Fatalf("les listes vides doivent être initialisées: %+v", data)
	}
}
