package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentCourseReaderStub struct {
	courses []StudentCourse
	calls   int
	userID  domaine.UserID
	err     error
}

func (s *studentCourseReaderStub) ListStudentCourses(
	_ context.Context,
	userID domaine.UserID,
) ([]StudentCourse, error) {
	s.calls++
	s.userID = userID
	return s.courses, s.err
}

func TestListStudentCoursesRequiresStudentAndReturnsPublishedCourseData(t *testing.T) {
	reader := &studentCourseReaderStub{
		courses: []StudentCourse{{
			ID:        testCourseID,
			ClassID:   testClassID,
			ClassName: "3e B",
			Title:     "Fonctions affines",
		}},
	}
	service, err := NewListStudentCourses(reader)
	if err != nil {
		t.Fatal(err)
	}

	courses, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if reader.calls != 1 || reader.userID.String() != testUserID {
		t.Fatalf("lecture inattendue: %+v", reader)
	}
	if len(courses) != 1 || courses[0].ClassName != "3e B" {
		t.Fatalf("cours renvoyés inattendus: %+v", courses)
	}
}

func TestListStudentCoursesRejectsTeacher(t *testing.T) {
	reader := &studentCourseReaderStub{}
	service, err := NewListStudentCourses(reader)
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
