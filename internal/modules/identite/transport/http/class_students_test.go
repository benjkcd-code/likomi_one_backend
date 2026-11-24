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

type classStudentListerStub struct {
	students []application.ClassStudent
	err      error
}

func (s *classStudentListerStub) Execute(
	_ context.Context,
	_ application.Principal,
	_ string,
) ([]application.ClassStudent, error) {
	return s.students, s.err
}

func TestClassStudentsHTTPListeLesEleves(t *testing.T) {
	naissance := time.Date(2009, 11, 16, 0, 0, 0, 0, time.UTC)
	service := &classStudentListerStub{students: []application.ClassStudent{{
		ID:        "eleve-1",
		FirstName: "Ravie",
		LastName:  "Samba",
		Gender:    "female",
		BirthDate: &naissance,
		JoinedAt:  time.Date(2026, 11, 16, 16, 16, 22, 0, time.UTC),
	}}}
	handler, err := NewClassStudentsHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler(response, classStudentsRequest(t))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	var body struct {
		Students []struct {
			ID        string  `json:"id"`
			FirstName string  `json:"first_name"`
			Gender    string  `json:"gender"`
			BirthDate *string `json:"birth_date"`
			JoinedAt  string  `json:"joined_at"`
		} `json:"students"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if len(body.Students) != 1 {
		t.Fatalf("élèves inattendus: %+v", body.Students)
	}
	eleve := body.Students[0]
	if eleve.FirstName != "Ravie" || eleve.Gender != "female" {
		t.Fatalf("élève inattendu: %+v", eleve)
	}
	if eleve.BirthDate == nil || *eleve.BirthDate != "2009-11-16" {
		t.Fatalf("date de naissance inattendue: %v", eleve.BirthDate)
	}
	if eleve.JoinedAt != "2026-11-16T16:16:22Z" {
		t.Fatalf("date d'entrée inattendue: %q", eleve.JoinedAt)
	}
}

func TestClassStudentsHTTPRendUneListeVideSansDateNulle(t *testing.T) {
	service := &classStudentListerStub{students: []application.ClassStudent{{
		ID:        "eleve-2",
		FirstName: "Sans",
		LastName:  "Date",
		JoinedAt:  time.Now().UTC(),
	}}}
	handler, err := NewClassStudentsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler(response, classStudentsRequest(t))

	var body struct {
		Students []struct {
			Gender    string  `json:"gender"`
			BirthDate *string `json:"birth_date"`
		} `json:"students"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body.Students[0].BirthDate != nil {
		t.Fatalf("la date absente doit rester nulle: %v", body.Students[0].BirthDate)
	}
	if body.Students[0].Gender != "" {
		t.Fatalf("le sexe absent doit rester vide: %q", body.Students[0].Gender)
	}
}

func TestClassStudentsHTTPCacheUneClasseEtrangere(t *testing.T) {
	for _, attendu := range []error{
		application.ErrTeacherCourseNotFound,
		application.ErrTeacherCourseClassNotAssigned,
	} {
		handler, err := NewClassStudentsHandler(&classStudentListerStub{err: attendu}, nil)
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler(response, classStudentsRequest(t))

		if response.Code != stdhttp.StatusNotFound {
			t.Fatalf("%v: statut = %d, attendu 404", attendu, response.Code)
		}
	}
}

func TestClassStudentsHTTPExigeUneSession(t *testing.T) {
	handler, err := NewClassStudentsHandler(&classStudentListerStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/students",
		strings.NewReader(""),
	)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))

	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func classStudentsRequest(t *testing.T) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/students",
		strings.NewReader(""),
	)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		routeContext,
	))
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}
