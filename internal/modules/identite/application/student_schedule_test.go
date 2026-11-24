package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentScheduleReaderStub struct {
	slots  []StudentScheduleSlot
	userID domaine.UserID
	calls  int
	err    error
}

func (s *studentScheduleReaderStub) ListStudentSchedule(
	_ context.Context,
	userID domaine.UserID,
) ([]StudentScheduleSlot, error) {
	s.calls++
	s.userID = userID
	return s.slots, s.err
}

func TestListStudentScheduleRequiresStudentAndReturnsSlots(t *testing.T) {
	reader := &studentScheduleReaderStub{slots: []StudentScheduleSlot{{
		ID:        testCourseID,
		ClassID:   testClassID,
		ClassName: "3e B",
		Subject:   "Mathématiques",
		Teacher:   "Ada Lovelace",
		Weekday:   3,
		Time:      "8h – 10h",
		Room:      "B12",
	}}}
	service, err := NewListStudentSchedule(reader)
	if err != nil {
		t.Fatal(err)
	}

	slots, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if reader.calls != 1 || reader.userID.String() != testUserID {
		t.Fatalf("lecture inattendue: %+v", reader)
	}
	if len(slots) != 1 || slots[0].Weekday != 3 || slots[0].Room != "B12" {
		t.Fatalf("créneaux inattendus: %+v", slots)
	}
}

func TestListStudentScheduleRejectsNonStudent(t *testing.T) {
	reader := &studentScheduleReaderStub{}
	service, err := NewListStudentSchedule(reader)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
	)
	if !errors.Is(err, ErrStudentRoleRequired) || reader.calls != 0 {
		t.Fatalf("rôle refusé inattendu: erreur=%v appels=%d", err, reader.calls)
	}
}
