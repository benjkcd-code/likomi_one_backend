package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const attendanceStudentID = "aa111111-1111-4111-8111-111111111111"

type teacherClassAttendanceRepositoryStub struct {
	records  []TeacherClassAttendanceRecord
	readErr  error
	writeErr error
	readDay  time.Time
	writeDay time.Time
	classID  string
	written  []TeacherClassAttendanceRecord
}

func (s *teacherClassAttendanceRepositoryStub) ReadTeacherClassAttendance(
	_ context.Context,
	_ domaine.UserID,
	classID string,
	day time.Time,
) ([]TeacherClassAttendanceRecord, error) {
	s.classID = classID
	s.readDay = day
	return s.records, s.readErr
}

func (s *teacherClassAttendanceRepositoryStub) ReplaceTeacherClassAttendance(
	_ context.Context,
	_ domaine.UserID,
	classID string,
	day time.Time,
	records []TeacherClassAttendanceRecord,
) error {
	s.classID = classID
	s.writeDay = day
	s.written = records
	return s.writeErr
}

func TestTeacherClassAttendanceReadsDayRecords(t *testing.T) {
	repository := &teacherClassAttendanceRepositoryStub{
		records: []TeacherClassAttendanceRecord{{
			StudentID: attendanceStudentID,
			Status:    "present",
		}},
	}
	service, err := NewTeacherClassAttendance(repository)
	if err != nil {
		t.Fatal(err)
	}

	records, err := service.Read(
		context.Background(),
		teacherPrincipal(),
		eleveClasseID,
		"2026-11-12",
	)
	if err != nil {
		t.Fatalf("Read() erreur inattendue: %v", err)
	}
	if len(records) != 1 || records[0].Status != "present" {
		t.Fatalf("présences inattendues: %+v", records)
	}
	if repository.classID != eleveClasseID ||
		!repository.readDay.Equal(time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("paramètres de lecture inattendus: classe=%q jour=%v", repository.classID, repository.readDay)
	}
}

func TestTeacherClassAttendanceRejectsInvalidDateAndRole(t *testing.T) {
	repository := &teacherClassAttendanceRepositoryStub{}
	service, err := NewTeacherClassAttendance(repository)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Read(context.Background(), teacherPrincipal(), eleveClasseID, "2026-02-30"); !errors.Is(err, ErrInvalidTeacherClassAttendance) {
		t.Fatalf("date invalide acceptée: %v", err)
	}
	if err := service.Replace(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		eleveClasseID,
		"2026-11-12",
		nil,
	); !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("rôle élève accepté: %v", err)
	}
	if repository.readDay != (time.Time{}) || repository.writeDay != (time.Time{}) {
		t.Fatal("le dépôt ne doit pas être appelé pour une entrée invalide")
	}
}

func TestTeacherClassAttendanceValidatesAndNormalizesRecords(t *testing.T) {
	repository := &teacherClassAttendanceRepositoryStub{}
	service, err := NewTeacherClassAttendance(repository)
	if err != nil {
		t.Fatal(err)
	}
	input := []TeacherClassAttendanceRecord{{
		StudentID: "AA111111-1111-4111-8111-111111111111",
		Status:    "absent",
	}}
	if err := service.Replace(
		context.Background(),
		teacherPrincipal(),
		eleveClasseID,
		"2026-11-12",
		input,
	); err != nil {
		t.Fatalf("Replace() erreur inattendue: %v", err)
	}
	if len(repository.written) != 1 ||
		repository.written[0].StudentID != attendanceStudentID ||
		repository.written[0].Status != "absent" {
		t.Fatalf("valeurs transmises inattendues: %+v", repository.written)
	}

	for _, invalid := range [][]TeacherClassAttendanceRecord{
		{{StudentID: attendanceStudentID, Status: "late"}},
		{
			{StudentID: attendanceStudentID, Status: "present"},
			{StudentID: attendanceStudentID, Status: "absent"},
		},
	} {
		if err := service.Replace(
			context.Background(),
			teacherPrincipal(),
			eleveClasseID,
			"2026-11-12",
			invalid,
		); !errors.Is(err, ErrInvalidTeacherClassAttendance) {
			t.Fatalf("présences invalides acceptées: %v", err)
		}
	}
}

var _ TeacherClassAttendanceRepository = (*teacherClassAttendanceRepositoryStub)(nil)
