package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherClassAnnualHoursWriterStub struct {
	userID domaine.UserID
	class  string
	hours  int
	err    error
	calls  int
}

func (s *teacherClassAnnualHoursWriterStub) SetTeacherClassAnnualHours(
	_ context.Context,
	userID domaine.UserID,
	classID string,
	annualHours int,
) error {
	s.calls++
	s.userID = userID
	s.class = classID
	s.hours = annualHours
	return s.err
}

func TestSetTeacherClassAnnualHoursPersistsValidatedHours(t *testing.T) {
	writer := &teacherClassAnnualHoursWriterStub{}
	service, err := NewSetTeacherClassAnnualHours(writer)
	if err != nil {
		t.Fatal(err)
	}

	err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		"b1b2c3d4-e5f6-4711-8910-111213141516",
		840,
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if writer.calls != 1 || writer.userID.String() != testUserID ||
		writer.class != "b1b2c3d4-e5f6-4711-8910-111213141516" || writer.hours != 840 {
		t.Fatalf("heures non transmises au stockage: %+v", writer)
	}
}

func TestSetTeacherClassAnnualHoursRejectsInvalidHoursAndClass(t *testing.T) {
	writer := &teacherClassAnnualHoursWriterStub{}
	service, err := NewSetTeacherClassAnnualHours(writer)
	if err != nil {
		t.Fatal(err)
	}

	for _, hours := range []int{0, 2001} {
		err = service.Execute(
			context.Background(),
			authenticatedPrincipal(testUserID, domaine.RoleTeacher),
			"b1b2c3d4-e5f6-4711-8910-111213141516",
			hours,
		)
		if !errors.Is(err, ErrInvalidTeacherClassHours) {
			t.Fatalf("heures %d: erreur inattendue %v", hours, err)
		}
	}
	err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		"not-a-uuid",
		840,
	)
	if !errors.Is(err, ErrTeacherCourseNotFound) || writer.calls != 0 {
		t.Fatalf("classe invalide non refusée: erreur=%v appels=%d", err, writer.calls)
	}
}
