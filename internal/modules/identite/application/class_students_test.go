package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const eleveClasseID = "dd111111-1111-4111-8111-111111111111"

type classStudentReaderStub struct {
	students []ClassStudent
	err      error
	classID  string
	appels   int
}

func (s *classStudentReaderStub) ReadClassStudents(
	_ context.Context,
	_ domaine.UserID,
	classID string,
) ([]ClassStudent, error) {
	s.appels++
	s.classID = classID
	return s.students, s.err
}

func TestListClassStudentsRenvoieLesEleves(t *testing.T) {
	naissance := time.Date(2009, 11, 16, 0, 0, 0, 0, time.UTC)
	reader := &classStudentReaderStub{students: []ClassStudent{{
		ID:        "eleve-1",
		FirstName: "Ravie",
		LastName:  "Samba",
		Gender:    "female",
		BirthDate: &naissance,
		JoinedAt:  time.Now().UTC(),
	}}}
	service, err := NewListClassStudents(reader)
	if err != nil {
		t.Fatal(err)
	}

	students, err := service.Execute(context.Background(), teacherPrincipal(), eleveClasseID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if len(students) != 1 || students[0].FirstName != "Ravie" {
		t.Fatalf("élèves inattendus: %+v", students)
	}
	if students[0].Gender != "female" || students[0].BirthDate == nil {
		t.Fatalf("élève incomplet: %+v", students[0])
	}
	if reader.classID != eleveClasseID {
		t.Fatalf("classe transmise: %q", reader.classID)
	}
}

func TestListClassStudentsRenvoieUneListeVide(t *testing.T) {
	service, err := NewListClassStudents(&classStudentReaderStub{})
	if err != nil {
		t.Fatal(err)
	}

	students, err := service.Execute(context.Background(), teacherPrincipal(), eleveClasseID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if students == nil {
		t.Fatal("la liste doit être vide, jamais nulle")
	}
	if len(students) != 0 {
		t.Fatalf("élèves inattendus: %+v", students)
	}
}

func TestListClassStudentsExigeLeRoleProfesseur(t *testing.T) {
	reader := &classStudentReaderStub{}
	service, err := NewListClassStudents(reader)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		eleveClasseID,
	)
	if !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("erreur = %v, attendu rôle professeur", err)
	}
	if reader.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestListClassStudentsRefuseUnIdentifiantInvalide(t *testing.T) {
	reader := &classStudentReaderStub{}
	service, err := NewListClassStudents(reader)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(context.Background(), teacherPrincipal(), "pas-un-uuid"); !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("erreur = %v, attendue classe introuvable", err)
	}
	if reader.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestListClassStudentsPropageUneClasseEtrangere(t *testing.T) {
	service, err := NewListClassStudents(&classStudentReaderStub{
		err: ErrTeacherCourseClassNotAssigned,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(context.Background(), teacherPrincipal(), eleveClasseID); !errors.Is(err, ErrTeacherCourseClassNotAssigned) {
		t.Fatalf("erreur = %v, attendue classe non rattachée", err)
	}
}

var _ ClassStudentReader = (*classStudentReaderStub)(nil)
