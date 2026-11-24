package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type classSacDocumentsServiceStub struct {
	documentIDs []string
	classID     string
	subjectID   string
	listCalls   int
	saveCalls   int
}

func (s *classSacDocumentsServiceStub) List(
	_ context.Context,
	_ application.Principal,
	classID string,
) ([]string, error) {
	s.listCalls++
	s.classID = classID
	return s.documentIDs, nil
}

func (s *classSacDocumentsServiceStub) Replace(
	_ context.Context,
	_ application.Principal,
	classID string,
	documentIDs []string,
) error {
	s.saveCalls++
	s.classID = classID
	s.documentIDs = documentIDs
	return nil
}

func (s *classSacDocumentsServiceStub) ReplaceSubject(
	_ context.Context,
	_ application.Principal,
	classID, subjectID string,
	documentIDs []string,
) error {
	s.saveCalls++
	s.classID = classID
	s.subjectID = subjectID
	s.documentIDs = documentIDs
	return nil
}

func TestTeacherClassDocumentsReadReturnsIDs(t *testing.T) {
	service := &classSacDocumentsServiceStub{
		documentIDs: []string{httpTestCourseID},
	}
	handler, err := NewTeacherClassDocumentsReadHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := teacherClassDocumentsRequest(
		t,
		stdhttp.MethodGet,
		"/api/v1/teachers/classes/"+httpTestClassID+"/documents",
		"",
	)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var body struct {
		DocumentIDs []string `json:"document_ids"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusOK ||
		service.listCalls != 1 ||
		service.classID != httpTestClassID ||
		!reflect.DeepEqual(body.DocumentIDs, service.documentIDs) {
		t.Fatalf("lecture inattendue: %d %s %+v", response.Code, response.Body.String(), service)
	}
}

func TestTeacherClassDocumentsReplaceAcceptsEmptyList(t *testing.T) {
	service := &classSacDocumentsServiceStub{}
	handler, err := NewTeacherClassDocumentsReplaceHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := teacherClassDocumentsRequest(
		t,
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+httpTestClassID+"/documents",
		`{"document_ids":[]}`,
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusNoContent ||
		service.saveCalls != 1 ||
		service.classID != httpTestClassID ||
		len(service.documentIDs) != 0 {
		t.Fatalf("remplacement inattendu: %d %s %+v", response.Code, response.Body.String(), service)
	}
}

func TestTeacherClassSubjectDocumentsReplaceStoresIDs(t *testing.T) {
	service := &classSacDocumentsServiceStub{}
	handler, err := NewTeacherClassSubjectDocumentsReplaceHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := teacherClassDocumentsRequest(
		t,
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+httpTestClassID+"/subjects/"+httpTestCourseID+"/documents",
		`{"document_ids":["`+httpTestCourseID+`"]}`,
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpTestClassID)
	routeContext.URLParams.Add("subjectId", httpTestCourseID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != stdhttp.StatusNoContent ||
		service.classID != httpTestClassID ||
		service.subjectID != httpTestCourseID ||
		!reflect.DeepEqual(service.documentIDs, []string{httpTestCourseID}) {
		t.Fatalf("réponse inattendue: %d %s service=%+v",
			response.Code, response.Body.String(), service)
	}
}

func TestTeacherClassDocumentsReplaceRequiresDocumentIDs(t *testing.T) {
	service := &classSacDocumentsServiceStub{}
	handler, err := NewTeacherClassDocumentsReplaceHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := teacherClassDocumentsRequest(
		t,
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+httpTestClassID+"/documents",
		`{}`,
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusBadRequest || service.saveCalls != 0 {
		t.Fatalf("requête incomplète acceptée: %d %s", response.Code, response.Body.String())
	}
}

func teacherClassDocumentsRequest(
	t *testing.T,
	method, path, body string,
) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpTestClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}
