package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const (
	sharedNoteClassID   = "aa111111-1111-4111-8111-111111111111"
	sharedNoteSubjectID = "bb111111-1111-4111-8111-111111111111"
)

type teacherSubjectNoteWriterStub struct {
	classID   string
	subjectID string
	content   string
	err       error
}

func (s *teacherSubjectNoteWriterStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID string,
	subjectID string,
	content string,
) error {
	s.classID = classID
	s.subjectID = subjectID
	s.content = content
	return s.err
}

type studentSharedSubjectNotesReaderStub struct {
	notes []application.SharedClassSubjectNote
	err   error
}

func (s *studentSharedSubjectNotesReaderStub) Execute(
	context.Context,
	application.Principal,
) ([]application.SharedClassSubjectNote, error) {
	return s.notes, s.err
}

func TestSaveTeacherClassSubjectNoteHTTPStoresContent(t *testing.T) {
	service := &teacherSubjectNoteWriterStub{}
	handler, err := NewTeacherClassSubjectNoteHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+sharedNoteClassID+"/subjects/"+sharedNoteSubjectID+"/note",
		strings.NewReader(`{"content":"À réviser"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", sharedNoteClassID)
	routeContext.URLParams.Add("subjectId", sharedNoteSubjectID)
	ctx := context.WithValue(request.Context(), chi.RouteCtxKey, routeContext)
	request = request.WithContext(context.WithValue(ctx, principalContextKey{}, teacherTestPrincipal(t)))
	response := httptest.NewRecorder()

	handler(response, request)

	if response.Code != stdhttp.StatusNoContent {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.classID != sharedNoteClassID ||
		service.subjectID != sharedNoteSubjectID ||
		service.content != "À réviser" {
		t.Fatalf("contenu transmis inattendu: %+v", service)
	}
}

func TestListStudentSharedClassSubjectNotesHTTPReturnsResponse(t *testing.T) {
	updatedAt := time.Date(2026, 11, 9, 10, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	handler, err := NewStudentSharedClassSubjectNotesHandler(
		&studentSharedSubjectNotesReaderStub{notes: []application.SharedClassSubjectNote{{
			ClassSubjectID: sharedNoteSubjectID,
			ClassID:        sharedNoteClassID,
			ClassName:      "3e B",
			Subject:        "Mathématiques",
			Teacher:        "Ada Lovelace",
			Content:        "À réviser",
			UpdatedAt:      updatedAt,
		}}},
		slog.Default(),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/shared-class-notes", nil)
	request = request.WithContext(context.WithValue(request.Context(), principalContextKey{}, studentTestPrincipal(t)))
	response := httptest.NewRecorder()

	handler(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	var body struct {
		Notes []studentSharedClassSubjectNoteResponse `json:"notes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if len(body.Notes) != 1 {
		t.Fatalf("nombre de notes inattendu: %d", len(body.Notes))
	}
	note := body.Notes[0]
	if note.ClassSubjectID != sharedNoteSubjectID ||
		note.ClassID != sharedNoteClassID ||
		note.ClassName != "3e B" ||
		note.Content != "À réviser" ||
		note.UpdatedAt.Location() != time.UTC {
		t.Fatalf("note partagée inattendue: %+v", note)
	}
}
