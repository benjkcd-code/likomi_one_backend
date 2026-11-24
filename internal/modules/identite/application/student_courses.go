package application

import (
	"context"
	"errors"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var ErrStudentRoleRequired = errors.New("le rôle élève est requis")

type StudentCourse struct {
	ID        string
	ClassID   string
	ClassName string
	Title     string
	Sections  []CourseSection
}

type StudentCourseReader interface {
	ListStudentCourses(context.Context, domaine.UserID) ([]StudentCourse, error)
}

type ListStudentCourses struct {
	reader StudentCourseReader
}

func NewListStudentCourses(reader StudentCourseReader) (*ListStudentCourses, error) {
	if reader == nil {
		return nil, errors.New("le lecteur des cours élève est requis")
	}
	return &ListStudentCourses{reader: reader}, nil
}

func (uc *ListStudentCourses) Execute(
	ctx context.Context,
	principal Principal,
) ([]StudentCourse, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return nil, ErrStudentRoleRequired
	}
	courses, err := uc.reader.ListStudentCourses(ctx, principal.UserID())
	if err != nil {
		return nil, err
	}
	if courses == nil {
		courses = []StudentCourse{}
	}
	return courses, nil
}
