package application

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const classSacDocumentID = "f1b2c3d4-e5f6-4711-8910-111213141516"

type classSacDocumentsRepositoryStub struct {
	classID     string
	subjectID   string
	documentIDs []string
	listCalls   int
	saveCalls   int
	err         error
}

func (s *classSacDocumentsRepositoryStub) ListTeacherClassSacDocumentIDs(
	_ context.Context,
	_ domaine.UserID,
	classID string,
) ([]string, error) {
	s.listCalls++
	s.classID = classID
	return s.documentIDs, s.err
}

func (s *classSacDocumentsRepositoryStub) ReplaceTeacherClassSacDocuments(
	_ context.Context,
	_ domaine.UserID,
	classID string,
	documentIDs []string,
) error {
	s.saveCalls++
	s.classID = classID
	s.documentIDs = documentIDs
	return s.err
}

func (s *classSacDocumentsRepositoryStub) ReplaceTeacherClassSubjectSacDocumentIDs(
	_ context.Context,
	_ domaine.UserID,
	classID, subjectID string,
	documentIDs []string,
) error {
	s.saveCalls++
	s.classID = classID
	s.subjectID = subjectID
	s.documentIDs = documentIDs
	return s.err
}

func TestClassSacDocumentsServiceListsAndReplacesOrderedIDs(t *testing.T) {
	repository := &classSacDocumentsRepositoryStub{
		documentIDs: []string{classSacDocumentID},
	}
	service, err := NewClassSacDocumentsService(repository)
	if err != nil {
		t.Fatal(err)
	}

	got, err := service.List(
		context.Background(),
		teacherPrincipal(),
		" "+testClassID+" ",
	)
	if err != nil || !reflect.DeepEqual(got, []string{classSacDocumentID}) ||
		repository.classID != testClassID || repository.listCalls != 1 {
		t.Fatalf("lecture inattendue: ids=%v err=%v repository=%+v", got, err, repository)
	}

	replacement := []string{" " + classSacDocumentID + " "}
	if err := service.Replace(
		context.Background(),
		teacherPrincipal(),
		testClassID,
		replacement,
	); err != nil {
		t.Fatalf("remplacement refusé: %v", err)
	}
	if repository.saveCalls != 1 ||
		repository.classID != testClassID ||
		!reflect.DeepEqual(repository.documentIDs, []string{classSacDocumentID}) {
		t.Fatalf("remplacement inattendu: %+v", repository)
	}
}

func TestClassSacDocumentsServiceReplacesSubjectDocuments(t *testing.T) {
	repository := &classSacDocumentsRepositoryStub{}
	service, err := NewClassSacDocumentsService(repository)
	if err != nil {
		t.Fatal(err)
	}

	if err := service.ReplaceSubject(
		context.Background(),
		teacherPrincipal(),
		testClassID,
		classSacDocumentID,
		[]string{" " + classSacDocumentID + " "},
	); err != nil {
		t.Fatalf("remplacement refusé: %v", err)
	}
	if repository.classID != testClassID ||
		repository.subjectID != classSacDocumentID ||
		!reflect.DeepEqual(repository.documentIDs, []string{classSacDocumentID}) {
		t.Fatalf("remplacement inattendu: %+v", repository)
	}
}

func TestClassSacDocumentsServiceRejectsDuplicateAndInvalidIDs(t *testing.T) {
	repository := &classSacDocumentsRepositoryStub{}
	service, err := NewClassSacDocumentsService(repository)
	if err != nil {
		t.Fatal(err)
	}
	for _, documentIDs := range [][]string{
		{"invalid"},
		{classSacDocumentID, classSacDocumentID},
		{classSacDocumentID, strings.ToUpper(classSacDocumentID)},
	} {
		if err := service.Replace(
			context.Background(),
			teacherPrincipal(),
			testClassID,
			documentIDs,
		); !errors.Is(err, ErrInvalidSacDocument) {
			t.Fatalf("liste invalide acceptée %v: %v", documentIDs, err)
		}
	}
	if repository.saveCalls != 0 {
		t.Fatalf("une liste invalide a été enregistrée: %+v", repository)
	}
}
