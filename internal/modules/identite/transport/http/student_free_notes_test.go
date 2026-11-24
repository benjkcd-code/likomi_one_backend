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

type studentFreeNotesServiceStub struct {
	notes  []application.StudentFreeNote
	input  application.StudentFreeNoteInput
	noteID string
	calls  int
	err    error
}

func (stub *studentFreeNotesServiceStub) List(
	_ context.Context,
	_ application.Principal,
) ([]application.StudentFreeNote, error) {
	stub.calls++
	return stub.notes, stub.err
}

func (stub *studentFreeNotesServiceStub) Create(
	_ context.Context,
	_ application.Principal,
	input application.StudentFreeNoteInput,
) (application.StudentFreeNote, error) {
	stub.calls++
	stub.input = input
	return application.StudentFreeNote{
		ID:             httpTestCourseID,
		Content:        input.Content,
		ClassSubjectID: input.ClassSubjectID,
		Subject:        "Maths",
		BoldRanges:     input.BoldRanges,
		CreatedAt:      time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC),
		UpdatedAt:      time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC),
	}, stub.err
}

func (stub *studentFreeNotesServiceStub) Update(
	_ context.Context,
	_ application.Principal,
	noteID string,
	input application.StudentFreeNoteInput,
) (application.StudentFreeNote, error) {
	stub.calls++
	stub.noteID = noteID
	stub.input = input
	return application.StudentFreeNote{ID: noteID, Content: input.Content}, stub.err
}

func (stub *studentFreeNotesServiceStub) Delete(
	_ context.Context,
	_ application.Principal,
	noteID string,
) error {
	stub.calls++
	stub.noteID = noteID
	return stub.err
}

func TestStudentFreeNotesHTTPCreatesCourseLinkedNote(t *testing.T) {
	service := &studentFreeNotesServiceStub{}
	_, create, _, _, err := NewStudentFreeNotesHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/students/me/notes", strings.NewReader(
		`{"content":"À revoir","class_subject_id":"`+httpTestClassID+`","bold_ranges":[{"start":0,"end":2}]}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	create.ServeHTTP(response, request)

	var body studentFreeNoteResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusCreated ||
		body.ID != httpTestCourseID ||
		body.Subject != "Maths" ||
		body.ClassSubjectID != httpTestClassID ||
		len(body.BoldRanges) != 1 ||
		service.calls != 1 ||
		service.input.Content != "À revoir" {
		t.Fatalf("réponse inattendue: %d %s, service=%+v", response.Code, response.Body.String(), service)
	}
}

func TestStudentFreeNotesHTTPDeletesOnlyRequestedNote(t *testing.T) {
	service := &studentFreeNotesServiceStub{}
	_, _, _, remove, err := NewStudentFreeNotesHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodDelete,
		"/api/v1/students/me/notes/"+httpTestClassID,
		nil,
	)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("noteId", httpTestClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	remove.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusNoContent ||
		service.calls != 1 ||
		service.noteID != httpTestClassID {
		t.Fatalf("suppression inattendue: %d %s service=%+v", response.Code, response.Body.String(), service)
	}
}
