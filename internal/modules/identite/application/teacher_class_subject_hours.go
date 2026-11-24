package application

import (
	"context"
	"errors"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type TeacherClassSubjectAnnualHoursWriter interface {
	SetTeacherClassSubjectAnnualHours(
		context.Context,
		domaine.UserID,
		string,
		string,
		int,
	) error
}

type SetTeacherClassSubjectAnnualHours struct {
	writer TeacherClassSubjectAnnualHoursWriter
}

func NewSetTeacherClassSubjectAnnualHours(
	writer TeacherClassSubjectAnnualHoursWriter,
) (*SetTeacherClassSubjectAnnualHours, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur des heures de matière est requis")
	}
	return &SetTeacherClassSubjectAnnualHours{writer: writer}, nil
}

func (uc *SetTeacherClassSubjectAnnualHours) Execute(
	ctx context.Context,
	principal Principal,
	classID, subjectID string,
	annualHours int,
) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return ErrTeacherRoleRequired
	}
	if !uuidPattern.MatchString(classID) || !uuidPattern.MatchString(subjectID) {
		return ErrTeacherCourseNotFound
	}
	if annualHours < minTeacherClassAnnualHours ||
		annualHours > maxTeacherClassAnnualHours {
		return ErrInvalidTeacherClassHours
	}
	return uc.writer.SetTeacherClassSubjectAnnualHours(
		ctx,
		principal.UserID(),
		classID,
		subjectID,
		annualHours,
	)
}
