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

type studentScheduleListerStub struct {
	slots []application.StudentScheduleSlot
	err   error
	calls int
}

func (s *studentScheduleListerStub) Execute(
	_ context.Context,
	_ application.Principal,
) ([]application.StudentScheduleSlot, error) {
	s.calls++
	return s.slots, s.err
}

func TestStudentScheduleHTTPReturnsActiveClassSlots(t *testing.T) {
	service := &studentScheduleListerStub{slots: []application.StudentScheduleSlot{{
		ID:        httpTestCourseID,
		ClassID:   httpTestClassID,
		ClassName: "3e B",
		Subject:   "Mathématiques",
		Teacher:   "Ada Lovelace",
		Weekday:   3,
		Time:      "8h – 10h",
		Room:      "B12",
	}}}
	handler, err := NewStudentScheduleHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/schedule", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	body := response.Body.String()
	for _, field := range []string{
		`"weekday":3`,
		`"class_name":"3e B"`,
		`"subject":"Mathématiques"`,
		`"time":"8h – 10h"`,
		`"room":"B12"`,
	} {
		if !strings.Contains(body, field) {
			t.Fatalf("champ %s absent de la réponse: %d %s", field, response.Code, body)
		}
	}
	if response.Code != stdhttp.StatusOK || service.calls != 1 {
		t.Fatalf("réponse inattendue: %d %s", response.Code, body)
	}
}

func TestStudentScheduleHTTPRejectsTeacher(t *testing.T) {
	service := &studentScheduleListerStub{err: application.ErrStudentRoleRequired}
	handler, err := NewStudentScheduleHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/schedule", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusForbidden {
		t.Fatalf("statut inattendu: %d %s", response.Code, response.Body.String())
	}
}
