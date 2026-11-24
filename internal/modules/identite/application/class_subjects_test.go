package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const matiereClassID = "ee111111-1111-4111-8111-111111111111"

type classSubjectRepositoryStub struct {
	result      ClassSubjectResult
	err         error
	classID     string
	subject     string
	codeHash    string
	appels      int
	regenererOK bool
}

func (s *classSubjectRepositoryStub) AddClassSubject(
	_ context.Context,
	_ domaine.UserID,
	classID, subject string,
) (ClassSubjectResult, error) {
	s.appels++
	s.classID = classID
	s.subject = subject
	return s.result, s.err
}

func (s *classSubjectRepositoryStub) JoinClassByCode(
	_ context.Context,
	_ domaine.UserID,
	codeHash, subject string,
	regenerer func() (string, string, time.Time, error),
) (ClassSubjectResult, error) {
	s.appels++
	s.codeHash = codeHash
	s.subject = subject
	// Le callback n'est appelé que pour une classe sans code en clair.
	s.regenererOK = regenerer != nil
	return s.result, s.err
}

func TestAddClassSubjectAjouteLaMatiere(t *testing.T) {
	repository := &classSubjectRepositoryStub{result: ClassSubjectResult{
		ClassID:     matiereClassID,
		Name:        "3e B",
		Level:       "3e",
		SchoolName:  "Collège",
		SubjectName: "Mathématiques",
		JoinCode:    "AB3D-7K9M",
	}}
	service, err := NewAddClassSubject(repository)
	if err != nil {
		t.Fatal(err)
	}

	resultat, err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		matiereClassID,
		"  Mathématiques  ",
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if resultat.SubjectName != "Mathématiques" || resultat.JoinCode != "AB3D-7K9M" {
		t.Fatalf("résultat inattendu: %+v", resultat)
	}
	if repository.subject != "Mathématiques" {
		t.Fatalf("matière transmise: %q", repository.subject)
	}
}

func TestAddClassSubjectRefuseUneMatiereVideOuTropLongue(t *testing.T) {
	repository := &classSubjectRepositoryStub{}
	service, err := NewAddClassSubject(repository)
	if err != nil {
		t.Fatal(err)
	}

	for _, matiere := range []string{"", "   ", "a", string(make([]rune, 101))} {
		if _, err := service.Execute(
			context.Background(),
			teacherPrincipal(),
			matiereClassID,
			matiere,
		); !errors.Is(err, ErrInvalidTeacherCourse) {
			t.Fatalf("%q : erreur = %v, attendue matière invalide", matiere, err)
		}
	}
	if repository.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestAddClassSubjectRefuseUneClasseEtrangere(t *testing.T) {
	service, err := NewAddClassSubject(&classSubjectRepositoryStub{
		err: ErrTeacherCourseClassNotAssigned,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(context.Background(), teacherPrincipal(), matiereClassID, "Français")
	if !errors.Is(err, ErrTeacherCourseClassNotAssigned) {
		t.Fatalf("erreur = %v, attendue classe non rattachée", err)
	}
}

func TestAddClassSubjectSignaleUneMatiereDejaPresente(t *testing.T) {
	service, err := NewAddClassSubject(&classSubjectRepositoryStub{
		err: ErrClassSubjectExists,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(context.Background(), teacherPrincipal(), matiereClassID, "Français")
	if !errors.Is(err, ErrClassSubjectExists) {
		t.Fatalf("erreur = %v, attendue matière déjà présente", err)
	}
}

func TestAddClassSubjectExigeLeRoleProfesseur(t *testing.T) {
	repository := &classSubjectRepositoryStub{}
	service, err := NewAddClassSubject(repository)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		matiereClassID,
		"Français",
	)
	if !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("erreur = %v, attendu rôle professeur", err)
	}
	if repository.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestJoinClassByCodeHacheLeCodeSaisi(t *testing.T) {
	repository := &classSubjectRepositoryStub{result: ClassSubjectResult{
		ClassID:     matiereClassID,
		Name:        "3e B",
		Level:       "3e",
		SchoolName:  "Collège",
		SubjectName: "Français",
		JoinCode:    "AB3D-7K9M",
	}}
	service, err := NewJoinClassByCode(repository)
	if err != nil {
		t.Fatal(err)
	}

	resultat, err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		"ab3d-7k9m",
		"Français",
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if resultat.Name != "3e B" || resultat.JoinCode != "AB3D-7K9M" {
		t.Fatalf("résultat inattendu: %+v", resultat)
	}

	attendu, err := domaine.HashClassJoinCode("AB3D-7K9M")
	if err != nil {
		t.Fatal(err)
	}
	if repository.codeHash != attendu {
		t.Fatalf("empreinte transmise inattendue: %q", repository.codeHash)
	}
	if !repository.regenererOK {
		t.Fatal("le callback de régénération doit être fourni")
	}
}

func TestJoinClassByCodeRefuseUnCodeMalFormeSansAppel(t *testing.T) {
	repository := &classSubjectRepositoryStub{}
	service, err := NewJoinClassByCode(repository)
	if err != nil {
		t.Fatal(err)
	}

	for _, code := range []string{"", "K7P-2QX", "AB3D7K9"} {
		if _, err := service.Execute(
			context.Background(),
			teacherPrincipal(),
			code,
			"Français",
		); !errors.Is(err, ErrClassJoinCodeUnknown) {
			t.Fatalf("%q : erreur = %v, attendu code inconnu", code, err)
		}
	}
	if repository.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestJoinClassByCodePropageLesErreursMetier(t *testing.T) {
	cas := map[string]error{
		"code inconnu":       ErrClassJoinCodeUnknown,
		"hors etablissement": ErrClassOutsideSchool,
		"matiere existante":  ErrClassSubjectExists,
	}
	for nom, attendu := range cas {
		t.Run(nom, func(t *testing.T) {
			service, err := NewJoinClassByCode(&classSubjectRepositoryStub{err: attendu})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Execute(
				context.Background(),
				teacherPrincipal(),
				"AB3D-7K9M",
				"Français",
			); !errors.Is(err, attendu) {
				t.Fatalf("erreur = %v, attendue %v", err, attendu)
			}
		})
	}
}

var _ ClassSubjectRepository = (*classSubjectRepositoryStub)(nil)
