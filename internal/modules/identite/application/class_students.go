package application

import (
	"context"
	"errors"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

// ClassStudent décrit un élève réellement rattaché à une classe.
type ClassStudent struct {
	ID        string
	FirstName string
	LastName  string
	// Gender vaut "male" ou "female", ou une chaîne vide si non renseigné.
	Gender    string
	BirthDate *time.Time
	// JoinedAt est la date d'acceptation, ou de demande à défaut.
	JoinedAt time.Time
}

// ClassStudentReader lit les élèves d'une classe du professeur.
type ClassStudentReader interface {
	ReadClassStudents(context.Context, domaine.UserID, string) ([]ClassStudent, error)
}

// ListClassStudents renvoie les élèves acceptés dans une classe.
type ListClassStudents struct {
	reader ClassStudentReader
}

func NewListClassStudents(reader ClassStudentReader) (*ListClassStudents, error) {
	if reader == nil {
		return nil, errors.New("le lecteur des élèves de la classe est requis")
	}
	return &ListClassStudents{reader: reader}, nil
}

func (uc *ListClassStudents) Execute(
	ctx context.Context,
	principal Principal,
	classID string,
) ([]ClassStudent, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return nil, ErrTeacherRoleRequired
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return nil, ErrTeacherCourseNotFound
	}
	students, err := uc.reader.ReadClassStudents(ctx, principal.UserID(), classID)
	if err != nil {
		return nil, err
	}
	if students == nil {
		students = []ClassStudent{}
	}
	return students, nil
}
