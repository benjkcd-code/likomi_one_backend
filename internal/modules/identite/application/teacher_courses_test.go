package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const testCourseID = "d1b2c3d4-e5f6-4711-8910-111213141516"
const testClassID = "e1b2c3d4-e5f6-4711-8910-111213141516"

type teacherCourseRepositoryStub struct {
	courses       []TeacherCourse
	readTeacherID domaine.UserID
	readCalls     int
	readErr       error

	createInput  TeacherCourseInput
	createCourse TeacherCourse
	createCalls  int
	createErr    error

	updateCourseID string
	updateInput    TeacherCourseInput
	updateCourse   TeacherCourse
	updateCalls    int
	updateErr      error
}

func (s *teacherCourseRepositoryStub) ListTeacherCourses(
	_ context.Context,
	teacherID domaine.UserID,
) ([]TeacherCourse, error) {
	s.readCalls++
	s.readTeacherID = teacherID
	return s.courses, s.readErr
}

func (s *teacherCourseRepositoryStub) CreateTeacherCourse(
	_ context.Context,
	_ domaine.UserID,
	input TeacherCourseInput,
) (TeacherCourse, error) {
	s.createCalls++
	s.createInput = input
	return s.createCourse, s.createErr
}

func (s *teacherCourseRepositoryStub) UpdateTeacherCourse(
	_ context.Context,
	_ domaine.UserID,
	courseID string,
	input TeacherCourseInput,
) (TeacherCourse, error) {
	s.updateCalls++
	s.updateCourseID = courseID
	s.updateInput = input
	return s.updateCourse, s.updateErr
}

func TestListTeacherCoursesReturnsCoursesOfTeacher(t *testing.T) {
	repository := &teacherCourseRepositoryStub{
		courses: []TeacherCourse{{ID: testCourseID, Title: "Fonctions affines"}},
	}
	service, err := NewListTeacherCourses(repository)
	if err != nil {
		t.Fatal(err)
	}

	courses, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if repository.readCalls != 1 || repository.readTeacherID.String() != testUserID {
		t.Fatalf("lecture non limitée au professeur connecté: %+v", repository)
	}
	if len(courses) != 1 || courses[0].Title != "Fonctions affines" {
		t.Fatalf("cours renvoyés inattendus: %+v", courses)
	}
}

func TestListTeacherCoursesRejectsStudent(t *testing.T) {
	repository := &teacherCourseRepositoryStub{}
	service, err := NewListTeacherCourses(repository)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if !errors.Is(err, ErrTeacherRoleRequired) || repository.readCalls != 0 {
		t.Fatalf("rôle refusé inattendu: erreur=%v appels=%d", err, repository.readCalls)
	}
}

func TestSaveTeacherCourseCreatesThenUpdates(t *testing.T) {
	repository := &teacherCourseRepositoryStub{
		createCourse: TeacherCourse{ID: testCourseID, Title: "Suites numériques"},
		updateCourse: TeacherCourse{ID: testCourseID, Title: "Suites numériques"},
	}
	service, err := NewSaveTeacherCourse(repository)
	if err != nil {
		t.Fatal(err)
	}
	principal := authenticatedPrincipal(testUserID, domaine.RoleTeacher)
	input := TeacherCourseInput{
		ClassID:   " " + testClassID + " ",
		Title:     "  Suites numériques  ",
		Validated: true,
		Sections: []CourseSection{{
			Title: " Définition ",
			Blocks: []CourseBlock{{
				Kind: " paragraph ",
				Text: " Une suite est une liste ordonnée. ",
			}},
		}},
	}

	if _, err := service.Execute(context.Background(), principal, "", input); err != nil {
		t.Fatalf("création refusée: %v", err)
	}
	if repository.createCalls != 1 || repository.updateCalls != 0 {
		t.Fatalf("création attendue: %+v", repository)
	}
	if repository.createInput.ClassID != testClassID ||
		repository.createInput.Title != "Suites numériques" ||
		!repository.createInput.Validated {
		t.Fatalf("cours créé inattendu: %+v", repository.createInput)
	}
	if section := repository.createInput.Sections[0]; section.Title != "Définition" ||
		section.Blocks[0].Kind != "paragraph" ||
		section.Blocks[0].Text != "Une suite est une liste ordonnée." {
		t.Fatalf("sections non normalisées: %+v", repository.createInput.Sections)
	}

	updatedInput := TeacherCourseInput{
		ClassID: testClassID,
		Title:   "Suites numériques",
		Sections: []CourseSection{{
			Title: "Définition",
			Blocks: []CourseBlock{{Kind: "paragraph", Text: "Une suite est une liste ordonnée."}},
		}},
	}
	if _, err := service.Execute(context.Background(), principal, testCourseID, updatedInput); err != nil {
		t.Fatalf("mise à jour refusée: %v", err)
	}
	if repository.updateCalls != 1 || repository.updateCourseID != testCourseID {
		t.Fatalf("mise à jour attendue: %+v", repository)
	}
	if repository.updateInput.ClassID != testClassID {
		t.Fatalf("classe de mise à jour absente: %+v", repository.updateInput)
	}
}

func TestSaveTeacherCourseRejectsInvalidContent(t *testing.T) {
	validSection := []CourseSection{{
		Title:  "Cours",
		Blocks: []CourseBlock{{Kind: "paragraph", Text: "Contenu"}},
	}}
	for _, test := range []struct {
		name  string
		id    string
		input TeacherCourseInput
	}{
		{
			name:  "titre vide",
			input: TeacherCourseInput{ClassID: testClassID, Title: "  ", Sections: validSection},
		},
		{
			name:  "classe absente",
			input: TeacherCourseInput{Title: "Cours", Sections: validSection},
		},
		{
			name: "type de bloc inconnu",
			input: TeacherCourseInput{
				ClassID:  testClassID,
				Title:    "Cours",
				Sections: []CourseSection{{Title: "Cours", Blocks: []CourseBlock{{Kind: "video", Text: "x"}}}},
			},
		},
		{
			name: "section sans titre",
			input: TeacherCourseInput{
				ClassID:  testClassID,
				Title:    "Cours",
				Sections: []CourseSection{{Title: " ", Blocks: []CourseBlock{{Kind: "paragraph", Text: "x"}}}},
			},
		},
		{
			name: "bloc vide",
			input: TeacherCourseInput{
				ClassID:  testClassID,
				Title:    "Cours",
				Sections: []CourseSection{{Title: "Cours", Blocks: []CourseBlock{{Kind: "paragraph"}}}},
			},
		},
		{
			name:  "identifiant de cours invalide",
			id:    "pas-un-uuid",
			input: TeacherCourseInput{ClassID: testClassID, Title: "Cours", Sections: validSection},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &teacherCourseRepositoryStub{}
			service, err := NewSaveTeacherCourse(repository)
			if err != nil {
				t.Fatal(err)
			}
			_, err = service.Execute(
				context.Background(),
				authenticatedPrincipal(testUserID, domaine.RoleTeacher),
				test.id,
				test.input,
			)
			if err == nil {
				t.Fatalf("entrée invalide acceptée: %+v", test.input)
			}
			if repository.createCalls != 0 || repository.updateCalls != 0 {
				t.Fatalf("écriture malgré une entrée invalide: %+v", repository)
			}
		})
	}
}

func TestSaveTeacherCourseRejectsStudent(t *testing.T) {
	repository := &teacherCourseRepositoryStub{}
	service, err := NewSaveTeacherCourse(repository)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		"",
		TeacherCourseInput{
			ClassID: testClassID,
			Title:   "Cours",
			Sections: []CourseSection{
				{Title: "Cours", Blocks: []CourseBlock{{Kind: "paragraph", Text: "x"}}},
			},
		},
	)
	if !errors.Is(err, ErrTeacherRoleRequired) || repository.createCalls != 0 {
		t.Fatalf("rôle refusé inattendu: erreur=%v appels=%d", err, repository.createCalls)
	}
}

func TestSaveTeacherCourseKeepsRepositoryErrors(t *testing.T) {
	repository := &teacherCourseRepositoryStub{
		createErr: ErrTeacherCourseClassNotAssigned,
	}
	service, err := NewSaveTeacherCourse(repository)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		"",
		TeacherCourseInput{
			ClassID: testClassID,
			Title:   "Cours",
			Sections: []CourseSection{
				{Title: "Cours", Blocks: []CourseBlock{{Kind: "paragraph", Text: "x"}}},
			},
		},
	)
	if !errors.Is(err, ErrTeacherCourseClassNotAssigned) {
		t.Fatalf("erreur du repository perdue: %v", err)
	}
}
