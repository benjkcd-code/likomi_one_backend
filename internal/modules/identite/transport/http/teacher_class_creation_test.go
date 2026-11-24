package http

import (
	"context"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassCreatorStub struct {
	input   application.TeacherClassInput
	created application.CreatedTeacherClass
	err     error
	calls   int
}

func (s *teacherClassCreatorStub) Execute(
	_ context.Context,
	_ application.Principal,
	input application.TeacherClassInput,
) (application.CreatedTeacherClass, error) {
	s.calls++
	s.input = input
	return s.created, s.err
}

func TestCreateTeacherClassHTTPReturnsCreatedClass(t *testing.T) {
	service := &teacherClassCreatorStub{
		created: application.CreatedTeacherClass{
			TeacherClassRecord: application.TeacherClassRecord{
				ID:          "a1b2c3d4-e5f6-4711-8910-111213141516",
				Name:        "1ère C",
				Level:       "1ère",
				SchoolName:  "Établissement test",
				SubjectName: "Mathématiques",
			},
			JoinCode: "ABCD-EFGH",
		},
	}
	handler, err := NewTeacherClassCreationHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/teachers/classes", strings.NewReader(
		`{"school_id":"b1b2c3d4-e5f6-4711-8910-111213141516","name":"1ère C","level":"1ère","subject":"Mathématiques"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	for _, field := range []string{
		`"id":"a1b2c3d4-e5f6-4711-8910-111213141516"`,
		`"school_name":"Établissement test"`,
		`"subject_name":"Mathématiques"`,
		`"join_code":"ABCD-EFGH"`,
	} {
		if !strings.Contains(response.Body.String(), field) {
			t.Fatalf("champ %s absent de la réponse: %d %s", field, response.Code, response.Body.String())
		}
	}
	if response.Code != stdhttp.StatusCreated || service.calls != 1 {
		t.Fatalf("création inattendue: %d %s appels=%d", response.Code, response.Body.String(), service.calls)
	}
}

func TestCreateTeacherClassHTTPRejectsInvalidRequestAndUnassignedSchool(t *testing.T) {
	for _, test := range []struct {
		name   string
		body   string
		err    error
		status int
		code   string
	}{
		{
			name:   "champ inattendu",
			body:   `{"school_id":"b1b2c3d4-e5f6-4711-8910-111213141516","name":"1ère C","level":"1ère","subject":"Mathématiques","teacher_id":"other"}`,
			status: stdhttp.StatusBadRequest,
			code:   "invalid_request",
		},
		{
			name:   "école non rattachée",
			body:   `{"school_id":"b1b2c3d4-e5f6-4711-8910-111213141516","name":"1ère C","level":"1ère","subject":"Mathématiques"}`,
			err:    application.ErrTeacherSchoolNotAssigned,
			status: stdhttp.StatusForbidden,
			code:   "school_not_assigned",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &teacherClassCreatorStub{err: test.err}
			handler, err := NewTeacherClassCreationHandler(service, nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/teachers/classes", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			request = request.WithContext(context.WithValue(
				request.Context(),
				principalContextKey{},
				validTestPrincipal(t),
			))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
			}
			if test.err == nil && service.calls != 0 {
				t.Fatal("une requête invalide ne doit pas parvenir au cas d'usage")
			}
		})
	}
}
