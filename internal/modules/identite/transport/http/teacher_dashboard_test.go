package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherDashboardReaderStub struct {
	data application.TeacherDashboardData
}

func (s teacherDashboardReaderStub) Execute(
	_ context.Context,
	_ application.Principal,
	_ time.Time,
) (application.TeacherDashboardData, error) {
	return s.data, nil
}

func TestTeacherDashboardHandlerIncludesSyllabusItems(t *testing.T) {
	handler, err := NewTeacherDashboardHandler(teacherDashboardReaderStub{
		data: application.TeacherDashboardData{
			Classes: []application.TeacherDashboardClass{},
			Lessons: []application.TeacherDashboardLesson{},
			SyllabusItems: []application.TeacherDashboardSyllabusItem{{
				ID:                 "chapter-id",
				ChapterNumber:      3,
				ChapterTitle:       "Logarithme",
				Subtitles:          []string{"1.3 Remarque"},
				CompletedSubtitles: []string{},
				ClassName:          "4e",
				SubjectName:        "Français",
				SchoolName:         "Université ISTC",
				ScheduledOn:        time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
				Overdue:            true,
			}},
		},
	}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/teachers/dashboard?date=2026-11-23",
		nil,
	)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	var body struct {
		SyllabusItems []teacherDashboardSyllabusItemResponse `json:"syllabus_items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.SyllabusItems) != 1 {
		t.Fatalf("éléments du syllabus inattendus: %+v", body.SyllabusItems)
	}
	item := body.SyllabusItems[0]
	if item.ID != "chapter-id" ||
		item.ChapterNumber != 3 ||
		item.ChapterTitle != "Logarithme" ||
		len(item.Subtitles) != 1 ||
		item.Subtitles[0] != "1.3 Remarque" ||
		item.ScheduledOn != "2026-11-21" ||
		!item.Overdue {
		t.Fatalf("élément du syllabus incomplet: %+v", item)
	}
}
