package http

import (
	"context"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentCourseListerStub struct {
	courses []application.StudentCourse
	err     error
	calls   int
}

func (s *studentCourseListerStub) Execute(
	_ context.Context,
	_ application.Principal,
) ([]application.StudentCourse, error) {
	s.calls++
	return s.courses, s.err
}

func studentTestPrincipal(t *testing.T) application.Principal {
	t.Helper()
	now := time.Now().UTC()
	userID := domaine.UserID("a1b2c3d4-e5f6-4711-8910-111213141516")
	sessions := testSessionRepository{session: domaine.Session{
		ID:        domaine.SessionID("b1b2c3d4-e5f6-4711-8910-111213141516"),
		UserID:    userID,
		ExpiresAt: now.Add(time.Hour),
	}}
	users := testUserReader{user: domaine.User{ID: userID}}
	roles := testRoleRepository{roles: []domaine.Role{domaine.RoleStudent}}
	authenticator, err := application.NewAuthenticateSession(
		sessions,
		users,
		roles,
		testClock{now},
	)
	if err != nil {
		t.Fatalf("NewAuthenticateSession() erreur inattendue: %v", err)
	}
	principal, err := authenticator.AuthenticateSession(context.Background(), httpTestSecret)
	if err != nil {
		t.Fatalf("AuthenticateSession() erreur inattendue: %v", err)
	}
	return principal
}

func TestStudentCoursesHTTPReturnsCourseWithoutTeacherAnswers(t *testing.T) {
	service := &studentCourseListerStub{
		courses: []application.StudentCourse{{
			ID:        httpTestCourseID,
			ClassID:   httpTestClassID,
			ClassName: "3e B",
			Title:     "Fonctions affines",
			Sections: []application.CourseSection{{
				Title: "Cours",
				Blocks: []application.CourseBlock{{
					Kind:   "exercise",
					Text:   "Résous 2x = 8",
					Answer: "x = 4",
				}},
			}},
		}},
	}
	handler, err := NewStudentCoursesHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/courses", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	body := response.Body.String()
	for _, field := range []string{
		`"class_name":"3e B"`,
		`"title":"Fonctions affines"`,
		`"text":"Résous 2x = 8"`,
	} {
		if !strings.Contains(body, field) {
			t.Fatalf("champ %s absent de la réponse: %d %s", field, response.Code, body)
		}
	}
	if strings.Contains(body, "x = 4") || response.Code != stdhttp.StatusOK || service.calls != 1 {
		t.Fatalf("réponse élève inattendue: %d %s", response.Code, body)
	}
}
