package application

import (
	"context"
	"errors"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type StudentScheduleSlot struct {
	ID        string
	ClassID   string
	ClassName string
	Subject   string
	Teacher   string
	Weekday   int16
	Time      string
	Room      string
}

type StudentScheduleReader interface {
	ListStudentSchedule(context.Context, domaine.UserID) ([]StudentScheduleSlot, error)
}

type ListStudentSchedule struct {
	reader StudentScheduleReader
}

func NewListStudentSchedule(reader StudentScheduleReader) (*ListStudentSchedule, error) {
	if reader == nil {
		return nil, errors.New("le lecteur de l'emploi du temps élève est requis")
	}
	return &ListStudentSchedule{reader: reader}, nil
}

func (uc *ListStudentSchedule) Execute(
	ctx context.Context,
	principal Principal,
) ([]StudentScheduleSlot, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return nil, ErrStudentRoleRequired
	}
	slots, err := uc.reader.ListStudentSchedule(ctx, principal.UserID())
	if err != nil {
		return nil, err
	}
	if slots == nil {
		slots = []StudentScheduleSlot{}
	}
	return slots, nil
}
