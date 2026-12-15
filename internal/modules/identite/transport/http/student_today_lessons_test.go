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
)

type studentTodayLessonsListerStub struct {
	day   time.Time
	data  application.StudentTodayLessonsData
	err   error
	calls int
}

func (s *studentTodayLessonsListerStub) Execute(
	_ context.Context,
	_ application.Principal,
	day time.Time,
) (application.StudentTodayLessonsData, error) {
	s.calls++
	s.day = day
	return s.data, s.err
}

func TestStudentTodayLessonsHTTPReturnsScheduledLessonFields(t *testing.T) {
	startsAt := time.Date(2026, 11, 22, 8, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	endsAt := startsAt.Add(2 * time.Hour)
	service := &studentTodayLessonsListerStub{
		data: application.StudentTodayLessonsData{
			Lessons: []application.StudentTodayLesson{{
				ID:          httpTestCourseID,
				Title:       "Fonctions affines",
				StartsAt:    startsAt,
				EndsAt:      endsAt,
				Room:        "B12",
				ClassName:   "3e B",
				SubjectName: "Mathématiques",
				SchoolName:  "Lycée test",
				Status:      "planned",
			}},
			SyllabusItems: []application.StudentTodaySyllabusItem{{
				ID:                 "chapter-id",
				ChapterNumber:      3,
				ChapterTitle:       "Logarithme",
				Subtitles:          []string{"1.3 Remarque"},
				CompletedSubtitles: []string{"1.3 Remarque"},
				CompletedSubtitlesOn: map[string]time.Time{
					"1.3 Remarque": time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
				},
				ClassName:   "3e B",
				SubjectName: "Mathématiques",
				SchoolName:  "Lycée test",
				ScheduledOn: time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
				Overdue:     true,
			}},
		},
	}
	handler, err := NewStudentTodayLessonsHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/students/me/today-lessons?date=2026-11-22",
		nil,
	)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	body := response.Body.String()
	for _, field := range []string{
		`"date":"2026-11-22"`,
		`"title":"Fonctions affines"`,
		`"room":"B12"`,
		`"class_name":"3e B"`,
		`"subject_name":"Mathématiques"`,
		`"school_name":"Lycée test"`,
		`"status":"planned"`,
		`"syllabus_items":[`,
		`"chapter_number":3`,
		`"chapter_title":"Logarithme"`,
		`"subtitles":["1.3 Remarque"]`,
		`"completed_subtitles_on":{"1.3 Remarque":"2026-11-20"}`,
		`"scheduled_on":"2026-11-21"`,
		`"overdue":true`,
	} {
		if !strings.Contains(body, field) {
			t.Fatalf("champ %s absent de la réponse: %d %s", field, response.Code, body)
		}
	}
	if response.Code != stdhttp.StatusOK || service.calls != 1 ||
		service.day.Format("2006-01-02") != "2026-11-22" {
		t.Fatalf("réponse inattendue: %d %s, date=%s", response.Code, body, service.day)
	}
}

func TestStudentTodayLessonsHTTPRejectsInvalidDate(t *testing.T) {
	service := &studentTodayLessonsListerStub{}
	handler, err := NewStudentTodayLessonsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/students/me/today-lessons?date=not-a-date",
		nil,
	)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusBadRequest || service.calls != 0 {
		t.Fatalf("date invalide acceptée: %d %s", response.Code, response.Body.String())
	}
}
