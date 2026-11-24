package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherClassSubjectAnnualHoursWriterStub struct {
	classID   string
	subjectID string
	hours     int
	err       error
}

func (s *teacherClassSubjectAnnualHoursWriterStub) SetTeacherClassSubjectAnnualHours(
	_ context.Context,
	_ domaine.UserID,
	classID, subjectID string,
	hours int,
) error {
	s.classID = classID
	s.subjectID = subjectID
	s.hours = hours
	return s.err
}

func TestSetTeacherClassSubjectAnnualHoursPersistsValidatedHours(t *testing.T) {
	writer := &teacherClassSubjectAnnualHoursWriterStub{}
	service, err := NewSetTeacherClassSubjectAnnualHours(writer)
	if err != nil {
		t.Fatal(err)
	}

	err = service.Execute(
		context.Background(),
		teacherPrincipal(),
		testClassID,
		classSacDocumentID,
		840,
	)
	if err != nil {
		t.Fatalf("heures refusées: %v", err)
	}
	if writer.classID != testClassID ||
		writer.subjectID != classSacDocumentID ||
		writer.hours != 840 {
		t.Fatalf("heures non transmises au stockage: %+v", writer)
	}
}

func TestSetTeacherClassSubjectAnnualHoursRejectsInvalidInput(t *testing.T) {
	writer := &teacherClassSubjectAnnualHoursWriterStub{}
	service, err := NewSetTeacherClassSubjectAnnualHours(writer)
	if err != nil {
		t.Fatal(err)
	}
	for _, hours := range []int{0, 2001} {
		if err := service.Execute(
			context.Background(),
			teacherPrincipal(),
			testClassID,
			classSacDocumentID,
			hours,
		); !errors.Is(err, ErrInvalidTeacherClassHours) {
			t.Fatalf("heures invalides acceptées %d: %v", hours, err)
		}
	}
	if err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		"invalid",
		classSacDocumentID,
		840,
	); !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("classe invalide acceptée: %v", err)
	}
}
