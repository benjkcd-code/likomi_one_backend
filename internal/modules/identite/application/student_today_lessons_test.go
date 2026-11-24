package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentTodayLessonsReaderStub struct {
	userID  domaine.UserID
	day     time.Time
	data    StudentTodayLessonsData
	calls   int
}

func (s *studentTodayLessonsReaderStub) ReadStudentTodayLessons(
	_ context.Context,
	userID domaine.UserID,
	day time.Time,
) (StudentTodayLessonsData, error) {
	s.calls++
	s.userID = userID
	s.day = day
	return s.data, nil
}

func TestListStudentTodayLessonsRequiresStudent(t *testing.T) {
	reader := &studentTodayLessonsReaderStub{}
	service, err := NewListStudentTodayLessons(reader)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		time.Now(),
	)
	if !errors.Is(err, ErrStudentRoleRequired) || reader.calls != 0 {
		t.Fatalf("rôle élève requis: erreur=%v appels=%d", err, reader.calls)
	}
}

func TestListStudentTodayLessonsPassesDateAndReturnsEmptyList(t *testing.T) {
	day := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	reader := &studentTodayLessonsReaderStub{}
	service, err := NewListStudentTodayLessons(reader)
	if err != nil {
		t.Fatal(err)
	}
	data, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		day,
	)
	if err != nil {
		t.Fatal(err)
	}
	if reader.calls != 1 || reader.userID.String() != testUserID ||
		!reader.day.Equal(day) || data.Lessons == nil || len(data.Lessons) != 0 ||
		data.SyllabusItems == nil || len(data.SyllabusItems) != 0 {
		t.Fatalf("résultat inattendu: données=%+v lecteur=%+v", data, reader)
	}
}
