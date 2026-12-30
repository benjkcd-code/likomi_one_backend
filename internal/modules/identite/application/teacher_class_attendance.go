package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidTeacherClassAttendance       = errors.New("les données de présence sont invalides")
	ErrTeacherClassAttendanceRosterChanged = errors.New("la liste des élèves de la classe a changé")
)

const maxTeacherClassAttendanceRecords = 2000

type TeacherClassAttendanceRecord struct {
	StudentID string
	Status    string
}

type TeacherClassAttendanceRepository interface {
	ReadTeacherClassAttendance(
		context.Context,
		domaine.UserID,
		string,
		time.Time,
	) ([]TeacherClassAttendanceRecord, error)
	ReplaceTeacherClassAttendance(
		context.Context,
		domaine.UserID,
		string,
		time.Time,
		[]TeacherClassAttendanceRecord,
	) error
}

type TeacherClassAttendance struct {
	repository TeacherClassAttendanceRepository
}

func NewTeacherClassAttendance(
	repository TeacherClassAttendanceRepository,
) (*TeacherClassAttendance, error) {
	if repository == nil {
		return nil, errors.New("le dépôt des présences de classe est requis")
	}
	return &TeacherClassAttendance{repository: repository}, nil
}

func (uc *TeacherClassAttendance) Read(
	ctx context.Context,
	principal Principal,
	classID string,
	date string,
) ([]TeacherClassAttendanceRecord, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return nil, ErrTeacherRoleRequired
	}
	day, err := parseTeacherAttendanceDate(date)
	if err != nil || !uuidPattern.MatchString(strings.TrimSpace(classID)) {
		return nil, ErrInvalidTeacherClassAttendance
	}
	records, err := uc.repository.ReadTeacherClassAttendance(
		ctx,
		principal.UserID(),
		strings.TrimSpace(classID),
		day,
	)
	if err != nil {
		return nil, err
	}
	if records == nil {
		records = []TeacherClassAttendanceRecord{}
	}
	return records, nil
}

func (uc *TeacherClassAttendance) Replace(
	ctx context.Context,
	principal Principal,
	classID string,
	date string,
	records []TeacherClassAttendanceRecord,
) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return ErrTeacherRoleRequired
	}
	day, err := parseTeacherAttendanceDate(date)
	if err != nil || !uuidPattern.MatchString(strings.TrimSpace(classID)) {
		return ErrInvalidTeacherClassAttendance
	}
	normalized, err := normalizeTeacherClassAttendance(records)
	if err != nil {
		return err
	}
	return uc.repository.ReplaceTeacherClassAttendance(
		ctx,
		principal.UserID(),
		strings.TrimSpace(classID),
		day,
		normalized,
	)
}

func parseTeacherAttendanceDate(value string) (time.Time, error) {
	day, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil || day.Format("2006-01-02") != strings.TrimSpace(value) {
		return time.Time{}, ErrInvalidTeacherClassAttendance
	}
	return day, nil
}

func normalizeTeacherClassAttendance(
	records []TeacherClassAttendanceRecord,
) ([]TeacherClassAttendanceRecord, error) {
	if len(records) > maxTeacherClassAttendanceRecords {
		return nil, ErrInvalidTeacherClassAttendance
	}
	normalized := make([]TeacherClassAttendanceRecord, 0, len(records))
	seen := make(map[string]struct{}, len(records))
	for _, record := range records {
		studentID := strings.TrimSpace(record.StudentID)
		if !uuidPattern.MatchString(studentID) ||
			(record.Status != "present" && record.Status != "absent") {
			return nil, ErrInvalidTeacherClassAttendance
		}
		studentID = strings.ToLower(studentID)
		if _, exists := seen[studentID]; exists {
			return nil, fmt.Errorf("%w: élève en double", ErrInvalidTeacherClassAttendance)
		}
		seen[studentID] = struct{}{}
		normalized = append(normalized, TeacherClassAttendanceRecord{
			StudentID: studentID,
			Status:    record.Status,
		})
	}
	return normalized, nil
}
