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
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const httpTestCourseID = "d1b2c3d4-e5f6-4711-8910-111213141516"
const httpTestClassID = "e1b2c3d4-e5f6-4711-8910-111213141516"

type teacherCourseReaderStub struct {
	courses []application.TeacherCourse
	err     error
	calls   int
}

func (s *teacherCourseReaderStub) Execute(
	_ context.Context,
	_ application.Principal,
) ([]application.TeacherCourse, error) {
	s.calls++
	return s.courses, s.err
}

type teacherCourseSaverStub struct {
	course   application.TeacherCourse
	err      error
	calls    int
	courseID string
	input    application.TeacherCourseInput
}

func (s *teacherCourseSaverStub) Execute(
	_ context.Context,
	_ application.Principal,
	courseID string,
	input application.TeacherCourseInput,
) (application.TeacherCourse, error) {
	s.calls++
	s.courseID = courseID
	s.input = input
	return s.course, s.err
}

func teacherTestPrincipal(t *testing.T) application.Principal {
	t.Helper()
	now := time.Now().UTC()
	userID := domaine.UserID("a1b2c3d4-e5f6-4711-8910-111213141516")
	sessions := testSessionRepository{session: domaine.Session{
		ID:        domaine.SessionID("b1b2c3d4-e5f6-4711-8910-111213141516"),
		UserID:    userID,
		ExpiresAt: now.Add(time.Hour),
	}}
	users := testUserReader{user: domaine.User{ID: userID}}
	roles := testRoleRepository{roles: []domaine.Role{domaine.RoleTeacher}}
	authenticator, err := application.NewAuthenticateSession(sessions, users, roles, testClock{now})
	if err != nil {
		t.Fatalf("NewAuthenticateSession() erreur inattendue: %v", err)
	}
	principal, err := authenticator.AuthenticateSession(context.Background(), httpTestSecret)
	if err != nil {
		t.Fatalf("AuthenticateSession() erreur inattendue: %v", err)
	}
	return principal
}

func teacherCourseRequest(
	t *testing.T,
	method, target, body string,
	courseID string,
) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if courseID != "" {
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add("courseId", courseID)
		request = request.WithContext(context.WithValue(
			request.Context(),
			chi.RouteCtxKey,
			routeContext,
		))
	}
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}

func TestTeacherCoursesHTTPListsCourses(t *testing.T) {
	service := &teacherCourseReaderStub{
		courses: []application.TeacherCourse{{
			ID:        httpTestCourseID,
			ClassID:   httpTestClassID,
			Title:     "Fonctions affines",
			Validated: true,
			Sections: []application.CourseSection{{
				Title: "Cours",
				Blocks: []application.CourseBlock{{
					Kind: "paragraph",
					Text: "Une fonction affine s'écrit ax + b.",
				}},
			}},
		}},
	}
	handler, err := NewTeacherCoursesHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}

	request := teacherCourseRequest(t, stdhttp.MethodGet, "/api/v1/teachers/courses", "", "")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	for _, field := range []string{
		`"id":"` + httpTestCourseID + `"`,
		`"class_id":"` + httpTestClassID + `"`,
		`"title":"Fonctions affines"`,
		`"status":"published"`,
		`"title":"Cours"`,
		`"kind":"paragraph"`,
	} {
		if !strings.Contains(response.Body.String(), field) {
			t.Fatalf("champ %s absent de la réponse: %d %s", field, response.Code, response.Body.String())
		}
	}
	if response.Code != stdhttp.StatusOK || service.calls != 1 {
		t.Fatalf("lecture inattendue: %d appels=%d", response.Code, service.calls)
	}
}

func TestTeacherCoursesHTTPRejectsStudentRole(t *testing.T) {
	service := &teacherCourseSaverStub{err: application.ErrTeacherRoleRequired}
	handler, err := NewTeacherCourseSaveHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := teacherCourseRequest(
		t,
		stdhttp.MethodPost,
		"/api/v1/teachers/courses",
		`{"class_id":"`+httpTestClassID+`","title":"Cours","validated":false,"sections":[]}`,
		"",
	)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusForbidden ||
		!strings.Contains(response.Body.String(), "teacher_role_required") {
		t.Fatalf("refus inattendu: %d %s", response.Code, response.Body.String())
	}
}

func TestTeacherCourseSaveHTTPCreatesCourse(t *testing.T) {
	service := &teacherCourseSaverStub{
		course: application.TeacherCourse{
			ID:      httpTestCourseID,
			ClassID: httpTestClassID,
			Title:   "Suites numériques",
		},
	}
	handler, err := NewTeacherCourseSaveHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := teacherCourseRequest(
		t,
		stdhttp.MethodPost,
		"/api/v1/teachers/courses",
		`{"class_id":"`+httpTestClassID+`","title":"Suites numériques","validated":false,`+
			`"source_ids":["`+httpTestSourceID+`"],`+
			`"sections":[{"title":"Cours","blocks":[{"kind":"exercise","text":"Exercice 1",`+
			`"attachment":"","answer":"Corrigé"}]}]}`,
		"",
	)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated || service.calls != 1 {
		t.Fatalf("création inattendue: %d %s", response.Code, response.Body.String())
	}
	if service.courseID != "" {
		t.Fatalf("identifiant de cours inattendu à la création: %q", service.courseID)
	}
	if service.input.ClassID != httpTestClassID || len(service.input.Sections) != 1 {
		t.Fatalf("cours reçu inattendu: %+v", service.input)
	}
	if len(service.input.SourceIDs) != 1 || service.input.SourceIDs[0] != httpTestSourceID {
		t.Fatalf("sources reçues inattendues: %+v", service.input.SourceIDs)
	}
	block := service.input.Sections[0].Blocks[0]
	if block.Kind != "exercise" || block.Answer != "Corrigé" {
		t.Fatalf("bloc reçu inattendu: %+v", block)
	}
}

func TestTeacherCourseSaveHTTPUpdatesCourse(t *testing.T) {
	service := &teacherCourseSaverStub{
		course: application.TeacherCourse{
			ID:        httpTestCourseID,
			ClassID:   httpTestClassID,
			Title:     "Suites numériques",
			Validated: true,
		},
	}
	handler, err := NewTeacherCourseSaveHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := teacherCourseRequest(
		t,
		stdhttp.MethodPut,
		"/api/v1/teachers/courses/"+httpTestCourseID,
		`{"class_id":"`+httpTestClassID+`","title":"Suites numériques","validated":true,"sections":[]}`,
		httpTestCourseID,
	)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusOK || service.calls != 1 {
		t.Fatalf("mise à jour inattendue: %d %s", response.Code, response.Body.String())
	}
	if service.courseID != httpTestCourseID || !service.input.Validated {
		t.Fatalf("mise à jour reçue inattendue: %q %+v", service.courseID, service.input)
	}
	if service.input.ClassID != httpTestClassID {
		t.Fatalf("classe de mise à jour absente: %+v", service.input)
	}
}

func TestTeacherCourseSaveHTTPMapsErrors(t *testing.T) {
	for _, test := range []struct {
		name        string
		body        string
		contentType string
		err         error
		status      int
		code        string
	}{
		{
			name:   "contenu invalide",
			body:   `{"class_id":"` + httpTestClassID + `","title":"","sections":[]}`,
			err:    application.ErrInvalidTeacherCourse,
			status: stdhttp.StatusBadRequest,
			code:   "invalid_request",
		},
		{
			name:   "cours introuvable",
			body:   `{"title":"Cours","sections":[]}`,
			err:    application.ErrTeacherCourseNotFound,
			status: stdhttp.StatusNotFound,
			code:   "course_not_found",
		},
		{
			name:   "classe non rattachée",
			body:   `{"class_id":"` + httpTestClassID + `","title":"Cours","sections":[]}`,
			err:    application.ErrTeacherCourseClassNotAssigned,
			status: stdhttp.StatusForbidden,
			code:   "class_not_assigned",
		},
		{
			name:        "contenu non JSON",
			body:        `{"title":"Cours"}`,
			contentType: "text/plain",
			status:      stdhttp.StatusUnsupportedMediaType,
			code:        "unsupported_media_type",
		},
		{
			name:   "champ inattendu",
			body:   `{"title":"Cours","sections":[],"owner":"autre"}`,
			status: stdhttp.StatusBadRequest,
			code:   "invalid_request",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &teacherCourseSaverStub{err: test.err}
			handler, err := NewTeacherCourseSaveHandler(
				service,
				slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
			)
			if err != nil {
				t.Fatal(err)
			}
			request := teacherCourseRequest(
				t,
				stdhttp.MethodPost,
				"/api/v1/teachers/courses",
				test.body,
				"",
			)
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.status ||
				!strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("erreur inattendue: %d %s", response.Code, response.Body.String())
			}
		})
	}
}
