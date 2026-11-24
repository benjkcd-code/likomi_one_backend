package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentNotebookReaderStub struct {
	notebook StudentNotebook
	err      error
	student  domaine.UserID
	calls    int
}

func (s *studentNotebookReaderStub) ReadStudentNotebook(
	_ context.Context,
	studentID domaine.UserID,
) (StudentNotebook, error) {
	s.calls++
	s.student = studentID
	return s.notebook, s.err
}

func TestReadStudentNotebookRequiresAuthenticatedStudent(t *testing.T) {
	reader := &studentNotebookReaderStub{}
	service, err := NewReadStudentNotebook(reader)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(context.Background(), Principal{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("session absente: erreur=%v", err)
	}
	if _, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
	); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("rôle professeur: erreur=%v", err)
	}
	if reader.calls != 0 {
		t.Fatal("les requêtes non authentifiées ne doivent pas atteindre le repository")
	}
}

func TestReadStudentNotebookReturnsClassAndDefaults(t *testing.T) {
	reader := &studentNotebookReaderStub{notebook: StudentNotebook{
		Profile: StudentNotebookProfile{
			FirstName: "Awa",
			LastName:  "Mabiala",
			Phone:     "+242060000007",
			Email:     "awa@example.test",
			BirthDate: "2010-03-12",
		},
		ClassName:  "3e B",
		ClassLevel: "3e",
		SchoolName: "Lycée test",
		Classes: []StudentNotebookClass{{
			ID:         testUserID,
			Name:       "3e B",
			Level:      "3e",
			SchoolName: "Lycée test",
			Access:     StudentNotebookAccessFull,
		}},
		Subjects: []StudentNotebookSubject{{
			Name: "Mathématiques",
			Chapters: []StudentNotebookChapter{{
				Title:                "Fonctions affines",
				Subchapters:          []string{"Définition"},
				CompletedSubchapters: []string{"Définition"},
				Courses: []StudentNotebookCourse{{
					ID:      "course-1",
					Title:   "Cours sur les fonctions affines",
					Content: "Une fonction affine s'écrit f(x) = ax + b.",
					Summary: "Forme f(x) = ax + b.",
				}},
			}},
		}},
	}}
	service, err := NewReadStudentNotebook(reader)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil {
		t.Fatal(err)
	}
	if reader.student.String() != testUserID ||
		result.Profile.FirstName != "Awa" ||
		result.Profile.LastName != "Mabiala" ||
		result.Profile.Phone != "+242060000007" ||
		result.Profile.Email != "awa@example.test" ||
		result.Profile.BirthDate != "2010-03-12" ||
		result.ClassName != "3e B" ||
		result.ClassLevel != "3e" ||
		result.SchoolName != "Lycée test" ||
		len(result.Classes) != 1 ||
		result.Classes[0].Name != "3e B" ||
		result.Access != StudentNotebookAccessFull ||
		len(result.Subjects) != 1 ||
		result.Subjects[0].Name != "Mathématiques" ||
		len(result.Subjects[0].Chapters) != 1 ||
		result.Subjects[0].Chapters[0].Title != "Fonctions affines" ||
		len(result.Subjects[0].Chapters[0].Subchapters) != 1 ||
		result.Subjects[0].Chapters[0].Subchapters[0] != "Définition" ||
		len(result.Subjects[0].Chapters[0].Courses) != 1 ||
		result.Subjects[0].Chapters[0].Courses[0].Summary != "Forme f(x) = ax + b." {
		t.Fatalf("cahier élève inattendu: %+v", result)
	}
}

func TestReadStudentNotebookDefaultsSyllabusCollections(t *testing.T) {
	reader := &studentNotebookReaderStub{notebook: StudentNotebook{
		Subjects: []StudentNotebookSubject{{
			Name: "Mathématiques",
			Chapters: []StudentNotebookChapter{{
				Title: "Fonctions affines",
			}},
		}},
	}}
	service, err := NewReadStudentNotebook(reader)
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Subjects[0].Chapters == nil ||
		result.Subjects[0].Chapters[0].Subchapters == nil ||
		result.Subjects[0].Chapters[0].CompletedSubchapters == nil ||
		result.Subjects[0].Chapters[0].Courses == nil {
		t.Fatal("les chapitres absents doivent être une liste vide")
	}
	if result.Classes == nil {
		t.Fatal("les classes absentes doivent être une liste vide")
	}
}
