package application

import (
	"context"
	"errors"
	"strings"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	minTeacherClassAnnualHours = 1
	maxTeacherClassAnnualHours = 2000
)

type TeacherClassAnnualHoursWriter interface {
	SetTeacherClassAnnualHours(context.Context, domaine.UserID, string, int) error
}

type SetTeacherClassAnnualHours struct {
	writer TeacherClassAnnualHoursWriter
}

func NewSetTeacherClassAnnualHours(
	writer TeacherClassAnnualHoursWriter,
) (*SetTeacherClassAnnualHours, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur du volume horaire de classe est requis")
	}
	return &SetTeacherClassAnnualHours{writer: writer}, nil
}

func (uc *SetTeacherClassAnnualHours) Execute(
	ctx context.Context,
	principal Principal,
	classID string,
	annualHours int,
) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return ErrTeacherRoleRequired
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return ErrTeacherCourseNotFound
	}
	if annualHours < minTeacherClassAnnualHours || annualHours > maxTeacherClassAnnualHours {
		return ErrInvalidTeacherClassHours
	}
	return uc.writer.SetTeacherClassAnnualHours(ctx, principal.UserID(), classID, annualHours)
}
