package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type classSubjectAdderStub struct {
	result  application.ClassSubjectResult
	err     error
	classID string
	subject string
	code    string
}

func (s *classSubjectAdderStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID, subject string,
) (application.ClassSubjectResult, error) {
	s.classID = classID
	s.subject = subject
	return s.result, s.err
}

// Ajoute une matière : même signature que le cas d'usage, mais lit le code.
type classJoinByCodeStub struct {
	result  application.ClassSubjectResult
	err     error
	code    string
	subject string
}

func (s *classJoinByCodeStub) Execute(
	_ context.Context,
	_ application.Principal,
	code, subject string,
) (application.ClassSubjectResult, error) {
	s.code = code
	s.subject = subject
	return s.result, s.err
}

func TestClassSubjectHTTPAjouteUneMatiere(t *testing.T) {
	service := &classSubjectAdderStub{result: application.ClassSubjectResult{
		ClassID:     httpDetailClassID,
		Name:        "3e B",
		Level:       "3e",
		SchoolName:  "Collège",
		SubjectName: "Français",
		JoinCode:    "AB3D-7K9M",
	}}
	handler, err := NewClassSubjectHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler(response, classSubjectRequest(t, stdhttp.MethodPost, `{"subject":"Français"}`))

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.classID != httpDetailClassID || service.subject != "Français" {
		t.Fatalf("entrée inattendue: %q %q", service.classID, service.subject)
	}
	var body classSubjectResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body.SubjectName != "Français" || body.JoinCode != "AB3D-7K9M" {
		t.Fatalf("réponse inattendue: %+v", body)
	}
	// Le code de classe ne change pas : l'élève n'a rien à ressaisir.
	if body.ID != httpDetailClassID {
		t.Fatalf("identifiant inattendu: %q", body.ID)
	}
}

func TestClassSubjectHTTPTraduitLesErreurs(t *testing.T) {
	cas := []struct {
		nom    string
		err    error
		statut int
		code   string
	}{
		{"matière existante", application.ErrClassSubjectExists, stdhttp.StatusConflict, "subject_exists"},
		{"classe inconnue", application.ErrTeacherCourseNotFound, stdhttp.StatusNotFound, "class_not_found"},
		{"hors périmètre", application.ErrTeacherCourseClassNotAssigned, stdhttp.StatusForbidden, "class_not_assigned"},
		{"matière invalide", application.ErrInvalidTeacherCourse, stdhttp.StatusBadRequest, "invalid_request"},
	}
	for _, test := range cas {
		t.Run(test.nom, func(t *testing.T) {
			handler, err := NewClassSubjectHandler(&classSubjectAdderStub{err: test.err}, nil)
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler(response, classSubjectRequest(t, stdhttp.MethodPost, `{"subject":"Français"}`))

			if response.Code != test.statut {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.statut)
			}
			var body map[string]string
			_ = json.Unmarshal(response.Body.Bytes(), &body)
			if body["error"] != test.code {
				t.Fatalf("code = %q, attendu %q", body["error"], test.code)
			}
		})
	}
}

func TestClassJoinByCodeHTTPRendLaClasseEtLeCode(t *testing.T) {
	service := &classJoinByCodeStub{result: application.ClassSubjectResult{
		ClassID:     httpDetailClassID,
		Name:        "Terminale C",
		Level:       "Terminale",
		SchoolName:  "Lycée test",
		SubjectName: "Français",
		JoinCode:    "ZX9Y-4PLM",
	}}
	handler, err := NewClassJoinByCodeHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/join",
		strings.NewReader(`{"code":"  AB3D-7K9M  ","subject":"Français"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))

	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.code != "AB3D-7K9M" || service.subject != "Français" {
		t.Fatalf("entrée inattendue: %q %q", service.code, service.subject)
	}
	var body classSubjectResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body.Name != "Terminale C" || body.JoinCode != "ZX9Y-4PLM" {
		t.Fatalf("réponse inattendue: %+v", body)
	}
}

func TestClassJoinByCodeHTTPTraduitLesErreurs(t *testing.T) {
	cas := []struct {
		nom    string
		err    error
		statut int
		code   string
	}{
		{"code inconnu", application.ErrClassJoinCodeUnknown, stdhttp.StatusNotFound, "class_code_unknown"},
		{"hors établissement", application.ErrClassOutsideSchool, stdhttp.StatusForbidden, "class_outside_school"},
		{"matière déjà enseignée", application.ErrClassSubjectExists, stdhttp.StatusConflict, "subject_exists"},
	}
	for _, test := range cas {
		t.Run(test.nom, func(t *testing.T) {
			handler, err := NewClassJoinByCodeHandler(&classJoinByCodeStub{err: test.err}, nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(
				stdhttp.MethodPost,
				"/api/v1/teachers/classes/join",
				strings.NewReader(`{"code":"AB3D-7K9M","subject":"Français"}`),
			)
			request.Header.Set("Content-Type", "application/json")
			request = request.WithContext(context.WithValue(
				request.Context(),
				principalContextKey{},
				teacherTestPrincipal(t),
			))

			response := httptest.NewRecorder()
			handler(response, request)

			if response.Code != test.statut {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.statut)
			}
			var body map[string]string
			_ = json.Unmarshal(response.Body.Bytes(), &body)
			if body["error"] != test.code {
				t.Fatalf("code = %q, attendu %q", body["error"], test.code)
			}
		})
	}
}

func TestClassSubjectHTTPExigeUneSession(t *testing.T) {
	handler, err := NewClassSubjectHandler(&classSubjectAdderStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/subjects",
		strings.NewReader(`{"subject":"Français"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpDetailClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))

	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func classSubjectRequest(t *testing.T, method, body string) *stdhttp.Request {
	request := httptest.NewRequest(
		method,
		"/api/v1/teachers/classes/"+httpDetailClassID+"/subjects",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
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
