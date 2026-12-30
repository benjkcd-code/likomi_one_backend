package http

import (
	"context"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentClassDocumentsStub struct {
	documents  []application.StudentClassDocument
	subjectID  string
	documentID string
	link       string
}

func (s *studentClassDocumentsStub) StudentClassDocuments(
	_ context.Context,
	_ application.Principal,
	subjectID string,
) ([]application.StudentClassDocument, error) {
	s.subjectID = subjectID
	return s.documents, nil
}

func (s *studentClassDocumentsStub) StudentClassDocumentLink(
	_ context.Context,
	_ application.Principal,
	subjectID string,
	documentID string,
) (string, time.Time, error) {
	s.subjectID = subjectID
	s.documentID = documentID
	return s.link, time.Now().Add(time.Hour), nil
}

func TestStudentClassDocumentsHandlerReturnsSharedDocuments(t *testing.T) {
	service := &studentClassDocumentsStub{
		documents: []application.StudentClassDocument{{
			ID:       "document-id",
			Title:    "Cours partagé",
			FileName: "cours.pdf",
		}},
	}
	list, _, err := NewStudentClassDocumentsHandlers(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Get("/subjects/{subjectId}/class-documents", list)
	request := httptest.NewRequest(stdhttp.MethodGet, "/subjects/subject-id/class-documents", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusOK ||
		!strings.Contains(response.Body.String(), `"title":"Cours partagé"`) ||
		service.subjectID != "subject-id" {
		t.Fatalf("réponse=%d %s matière=%s", response.Code, response.Body.String(), service.subjectID)
	}
}

func TestStudentClassDocumentLinkHandlerRedirects(t *testing.T) {
	service := &studentClassDocumentsStub{link: "https://storage.example.test/shared-file"}
	_, link, err := NewStudentClassDocumentsHandlers(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Get("/subjects/{subjectId}/class-documents/{documentId}", link)
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/subjects/subject-id/class-documents/document-id",
		nil,
	)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusTemporaryRedirect ||
		response.Header().Get("Location") != service.link ||
		service.subjectID != "subject-id" ||
		service.documentID != "document-id" {
		t.Fatalf("statut=%d location=%q matière=%s document=%s",
			response.Code, response.Header().Get("Location"), service.subjectID, service.documentID)
	}
}
