package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type teacherClassWriterStub struct {
	teacherID      domaine.UserID
	input          TeacherClassInput
	joinCodeHash   string
	joinCodeExpiry time.Time
	record         TeacherClassRecord
	err            error
	calls          int
}

func (s *teacherClassWriterStub) CreateTeacherClass(
	_ context.Context,
	teacherID domaine.UserID,
	input TeacherClassInput,
	joinCode string,
	joinCodeHash string,
	joinCodeExpiry time.Time,
) (TeacherClassRecord, error) {
	s.calls++
	s.teacherID = teacherID
	s.input = input
	s.joinCodeHash = joinCodeHash
	s.joinCodeExpiry = joinCodeExpiry
	return s.record, s.err
}

type teacherClassCreationClock struct{ now time.Time }

func (c teacherClassCreationClock) Maintenant() time.Time { return c.now }

func TestCreateTeacherClassCreatesClassForAssignedSchool(t *testing.T) {
	now := time.Date(2026, 11, 14, 3, 0, 0, 0, time.UTC)
	writer := &teacherClassWriterStub{
		record: TeacherClassRecord{
			ID:          "class-id",
			Name:        "1ère C",
			Level:       "1ère",
			SchoolName:  "Établissement test",
			SubjectName: "Mathématiques",
		},
	}
	service, err := NewCreateTeacherClass(writer, teacherClassCreationClock{now: now})
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		TeacherClassInput{
			SchoolID: "b1b2c3d4-e5f6-4711-8910-111213141516",
			Name:     " 1ère C ",
			Level:    " 1ère ",
			Subject:  " Mathématiques ",
		},
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if writer.calls != 1 || writer.teacherID.String() != testUserID {
		t.Fatalf("création non limitée au professeur connecté: %+v", writer)
	}
	if writer.input.Name != "1ère C" || writer.input.Level != "1ère" || writer.input.Subject != "Mathématiques" {
		t.Fatalf("champs non normalisés: %+v", writer.input)
	}
	if !writer.joinCodeExpiry.Equal(now.Add(90 * 24 * time.Hour)) {
		t.Fatalf("expiration du code inattendue: %s", writer.joinCodeExpiry)
	}
	hash, err := domaine.HashTeacherCode(result.JoinCode)
	if err != nil || hash != writer.joinCodeHash {
		t.Fatalf("le code renvoyé ne correspond pas au hash stocké: %q, %v", result.JoinCode, err)
	}
	if result.ID != writer.record.ID || result.SchoolName != writer.record.SchoolName {
		t.Fatalf("classe créée inattendue: %+v", result)
	}
}

func TestCreateTeacherClassRejectsNonTeacherAndInvalidInput(t *testing.T) {
	service, err := NewCreateTeacherClass(
		&teacherClassWriterStub{},
		teacherClassCreationClock{now: time.Now()},
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		TeacherClassInput{
			SchoolID: "b1b2c3d4-e5f6-4711-8910-111213141516",
			Name:     "1ère C",
			Level:    "1ère",
			Subject:  "Mathématiques",
		},
	)
	if !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("rôle refusé inattendu: %v", err)
	}

	writer := &teacherClassWriterStub{}
	service, err = NewCreateTeacherClass(writer, teacherClassCreationClock{now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		TeacherClassInput{Name: "1ère C", Level: "1ère", Subject: "Mathématiques"},
	)
	if !errors.Is(err, ErrInvalidTeacherClass) || writer.calls != 0 {
		t.Fatalf("entrée invalide non refusée: erreur=%v appels=%d", err, writer.calls)
	}
}
