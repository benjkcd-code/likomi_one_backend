package http

import (
	"context"
	"encoding/json"
	"errors"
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
	httpJoinClassID   = "11111111-1111-4111-8111-111111111111"
	httpJoinStudentID = "22222222-2222-4222-8222-222222222222"
)

type classJoinerStub struct {
	result           application.ClassJoinResult
	err              error
	token            string
	code             string
	sessionResult    application.ClassJoinResult
	sessionErr       error
	sessionPrincipal application.Principal
	sessionCalls     int
	calls            int
}

func (s *classJoinerStub) Execute(
	_ context.Context,
	token, code string,
) (application.ClassJoinResult, error) {
	s.calls++
	s.token = token
	s.code = code
	return s.result, s.err
}

func (s *classJoinerStub) ExecuteForStudent(
	_ context.Context,
	principal application.Principal,
	code string,
) (application.ClassJoinResult, error) {
	s.sessionCalls++
	s.sessionPrincipal = principal
	s.code = code
	return s.sessionResult, s.sessionErr
}

type classJoinSessionAuthenticatorStub struct {
	principal application.Principal
	token     string
	err       error
}

func (s *classJoinSessionAuthenticatorStub) AuthenticateSession(
	_ context.Context,
	token string,
) (application.Principal, error) {
	s.token = token
	return s.principal, s.err
}

type classJoinListerStub struct {
	requests []application.ClassJoinRequest
	err      error
}

type studentClassMembershipListerStub struct {
	memberships []application.StudentClassMembership
	err         error
}

func (s *studentClassMembershipListerStub) Execute(
	_ context.Context,
	_ application.Principal,
) ([]application.StudentClassMembership, error) {
	return s.memberships, s.err
}

func (s *classJoinListerStub) Execute(
	_ context.Context,
	_ application.Principal,
	_ string,
) ([]application.ClassJoinRequest, error) {
	return s.requests, s.err
}

type classJoinDeciderStub struct {
	err      error
	decision string
}

func (s *classJoinDeciderStub) Execute(
	_ context.Context,
	_ application.Principal,
	_, _, decision string,
) error {
	s.decision = decision
	return s.err
}

func TestClassJoinHTTPRattacheEtRenseigneLaClasse(t *testing.T) {
	expiresAt := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	service := &classJoinerStub{result: application.ClassJoinResult{
		Status:      application.ClassMembershipActive,
		AccessToken: "test-student-access-token",
		ExpiresAt:   expiresAt,
		Class: application.ClassSummary{
			ID:         httpJoinClassID,
			Name:       "3e B",
			Level:      "3e",
			SchoolName: "Collège Bo-yekoli",
		},
	}}
	handler, err := NewClassJoinHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/classes/join",
		strings.NewReader(`{"code":"AB3D-7K9M"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer jeton-rattachement")
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.token != "jeton-rattachement" || service.code != "AB3D-7K9M" {
		t.Fatalf("entrée inattendue: %q %q", service.token, service.code)
	}
	var body struct {
		Status      string    `json:"status"`
		AccessToken string    `json:"access_token"`
		TokenType   string    `json:"token_type"`
		ExpiresAt   time.Time `json:"expires_at"`
		Class       struct {
			ID         string `json:"id"`
			SchoolName string `json:"school_name"`
		} `json:"class"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body.Status != application.ClassMembershipActive ||
		body.AccessToken != "test-student-access-token" ||
		body.TokenType != "Bearer" ||
		!body.ExpiresAt.Equal(expiresAt) ||
		body.Class.ID != httpJoinClassID {
		t.Fatalf("réponse inattendue: %+v", body)
	}
	if strings.Contains(response.Body.String(), "code") {
		t.Fatal("la réponse ne doit pas renvoyer le code de classe")
	}
}

func TestClassJoinHTTPExigeUnJeton(t *testing.T) {
	handler, err := NewClassJoinHandler(&classJoinerStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/classes/join",
		strings.NewReader(`{"code":"AB3D-7K9M"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestClassJoinHTTPAcceptsAuthenticatedStudentSession(t *testing.T) {
	principal := studentTestPrincipal(t)
	service := &classJoinerStub{
		sessionResult: application.ClassJoinResult{
			Status: application.ClassMembershipPending,
			Class: application.ClassSummary{
				ID:   httpJoinClassID,
				Name: "3e B",
			},
		},
	}
	authenticator := &classJoinSessionAuthenticatorStub{principal: principal}
	handler, err := NewClassJoinHandlerWithSessions(service, authenticator, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/classes/join",
		strings.NewReader(`{"code":"AB3D-7K9M"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer student-session")
	response := httptest.NewRecorder()
	handler(response, request)

	var body struct {
		Status string `json:"status"`
		Class  *struct {
			Name string `json:"name"`
		} `json:"class"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusCreated ||
		authenticator.token != "student-session" ||
		service.sessionCalls != 1 ||
		service.sessionPrincipal.UserID() != principal.UserID() ||
		service.code != "AB3D-7K9M" ||
		body.Status != application.ClassMembershipPending ||
		body.Class != nil ||
		body.AccessToken != "" {
		t.Fatalf("rattachement par session inattendu: %d %s", response.Code, response.Body.String())
	}
}

func TestClassJoinHTTPUsesJoinTokenWhenBearerIsNotASession(t *testing.T) {
	service := &classJoinerStub{
		result: application.ClassJoinResult{
			Status:      application.ClassMembershipPending,
			AccessToken: "new-student-session",
			ExpiresAt:   time.Now().UTC().Add(7 * 24 * time.Hour),
		},
	}
	authenticator := &classJoinSessionAuthenticatorStub{err: application.ErrUnauthenticated}
	handler, err := NewClassJoinHandlerWithSessions(service, authenticator, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/classes/join",
		strings.NewReader(`{"code":"AB3D-7K9M"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer one-time-join-token")
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusCreated ||
		authenticator.token != "one-time-join-token" ||
		service.calls != 1 ||
		service.token != "one-time-join-token" ||
		strings.Contains(response.Body.String(), `"class"`) {
		t.Fatalf("demande par jeton de rattachement inattendue: %d %s", response.Code, response.Body.String())
	}
}

func TestClassJoinHTTPRejectsNonStudentSession(t *testing.T) {
	service := &classJoinerStub{sessionErr: application.ErrStudentRoleRequired}
	authenticator := &classJoinSessionAuthenticatorStub{principal: teacherTestPrincipal(t)}
	handler, err := NewClassJoinHandlerWithSessions(service, authenticator, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/classes/join",
		strings.NewReader(`{"code":"AB3D-7K9M"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer teacher-session")
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusForbidden ||
		service.sessionCalls != 1 ||
		service.token != "" {
		t.Fatalf("une session non élève a été acceptée: %d %s", response.Code, response.Body.String())
	}
}

func TestClassJoinHTTPDoesNotFallbackWhenSessionAuthenticationFailsTechnically(t *testing.T) {
	service := &classJoinerStub{}
	authenticator := &classJoinSessionAuthenticatorStub{err: errors.New("database unavailable")}
	handler, err := NewClassJoinHandlerWithSessions(service, authenticator, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/classes/join",
		strings.NewReader(`{"code":"AB3D-7K9M"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer student-session")
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusServiceUnavailable || service.calls != 0 {
		t.Fatalf("une panne d'authentification doit interrompre le rattachement: %d %s", response.Code, response.Body.String())
	}
}

func TestClassJoinHTTPTraduitLesErreurs(t *testing.T) {
	cas := []struct {
		nom    string
		err    error
		statut int
		code   string
	}{
		{"jeton invalide", application.ErrJoinTokenInvalid, stdhttp.StatusUnauthorized, "join_token_invalid"},
		{"code invalide", application.ErrClassCodeInvalid, stdhttp.StatusUnprocessableEntity, "class_code_invalid"},
		{"code expiré", application.ErrClassCodeExpired, stdhttp.StatusGone, "class_code_expired"},
		{"classe fermée", application.ErrClassClosed, stdhttp.StatusConflict, "class_closed"},
		{"classe pleine", application.ErrClassFull, stdhttp.StatusConflict, "class_full"},
	}
	for _, test := range cas {
		t.Run(test.nom, func(t *testing.T) {
			handler, err := NewClassJoinHandler(&classJoinerStub{err: test.err}, nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(
				stdhttp.MethodPost,
				"/api/v1/classes/join",
				strings.NewReader(`{"code":"AB3D-7K9M"}`),
			)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer jeton")
			response := httptest.NewRecorder()
			handler(response, request)

			if response.Code != test.statut {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.statut)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("réponse illisible: %v", err)
			}
			if body["error"] != test.code {
				t.Fatalf("code = %q, attendu %q", body["error"], test.code)
			}
		})
	}
}

func TestClassJoinRequestsHTTPListeLesDemandes(t *testing.T) {
	service := &classJoinListerStub{requests: []application.ClassJoinRequest{{
		StudentID:   httpJoinStudentID,
		FirstName:   "Ada",
		LastName:    "Lovelace",
		RequestedAt: time.Now().UTC(),
	}}}
	handler, err := NewClassJoinRequestsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, teacherRouteRequest(t, stdhttp.MethodGet, ""))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	var body struct {
		Requests []struct {
			StudentID string `json:"student_id"`
			FirstName string `json:"first_name"`
		} `json:"requests"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if len(body.Requests) != 1 || body.Requests[0].FirstName != "Ada" {
		t.Fatalf("réponse inattendue: %+v", body)
	}
}

func TestClassJoinRequestsHTTPRefuseUneAutreClasse(t *testing.T) {
	service := &classJoinListerStub{err: application.ErrTeacherCourseClassNotAssigned}
	handler, err := NewClassJoinRequestsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, teacherRouteRequest(t, stdhttp.MethodGet, ""))

	if response.Code != stdhttp.StatusForbidden {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestStudentClassMembershipsHTTPRetourneLesStatuts(t *testing.T) {
	requestedAt := time.Now().UTC().Truncate(time.Second)
	service := &studentClassMembershipListerStub{memberships: []application.StudentClassMembership{{
		ClassID:     httpJoinClassID,
		Status:      application.ClassMembershipPending,
		RequestedAt: requestedAt,
	}}}
	handler, err := NewStudentClassMembershipsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/class-memberships", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	var body struct {
		Memberships []struct {
			ClassID     string    `json:"class_id"`
			Status      string    `json:"status"`
			RequestedAt time.Time `json:"requested_at"`
		} `json:"memberships"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if len(body.Memberships) != 1 ||
		body.Memberships[0].ClassID != httpJoinClassID ||
		body.Memberships[0].Status != application.ClassMembershipPending ||
		!body.Memberships[0].RequestedAt.Equal(requestedAt) {
		t.Fatalf("réponse inattendue: %+v", body)
	}
}

func TestStudentClassMembershipsHTTPRefuseUneSessionSansEleve(t *testing.T) {
	handler, err := NewStudentClassMembershipsHandler(
		&studentClassMembershipListerStub{err: application.ErrStudentRoleRequired},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/class-memberships", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusForbidden ||
		!strings.Contains(response.Body.String(), "student_role_required") {
		t.Fatalf("réponse inattendue: %d (%s)", response.Code, response.Body.String())
	}
}

func TestClassJoinDecisionHTTPTransmetLaDecision(t *testing.T) {
	service := &classJoinDeciderStub{}
	handler, err := NewClassJoinDecisionHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, teacherRouteRequest(t, stdhttp.MethodPost, `{"status":"active"}`))

	if response.Code != stdhttp.StatusNoContent {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.decision != "active" {
		t.Fatalf("décision transmise = %q", service.decision)
	}
}

func TestClassJoinDecisionHTTPRefuseUneDecisionInvalide(t *testing.T) {
	service := &classJoinDeciderStub{err: application.ErrJoinDecisionInvalid}
	handler, err := NewClassJoinDecisionHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, teacherRouteRequest(t, stdhttp.MethodPost, `{"status":"peut-être"}`))

	if response.Code != stdhttp.StatusBadRequest {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestClassJoinDecisionHTTPRefuseUneClassePleine(t *testing.T) {
	service := &classJoinDeciderStub{err: application.ErrClassFull}
	handler, err := NewClassJoinDecisionHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, teacherRouteRequest(t, stdhttp.MethodPost, `{"status":"active"}`))

	if response.Code != stdhttp.StatusConflict || !strings.Contains(response.Body.String(), "class_full") {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
}

func teacherRouteRequest(t *testing.T, method, body string) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		method,
		"/api/v1/teachers/classes/"+httpJoinClassID+"/join-requests",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpJoinClassID)
	routeContext.URLParams.Add("studentId", httpJoinStudentID)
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
