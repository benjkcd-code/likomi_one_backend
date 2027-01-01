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

type studentAgendaListerStub struct {
	agenda application.StudentAgenda
	from   time.Time
	to     time.Time
	calls  int
	err    error
}

func (s *studentAgendaListerStub) Execute(
	_ context.Context,
	_ application.Principal,
	from, to time.Time,
) (application.StudentAgenda, error) {
	s.calls++
	s.from = from
	s.to = to
	return s.agenda, s.err
}

type studentAgendaScheduleListerStub struct {
	slots []application.StudentScheduleSlot
	calls int
	err   error
}

func (s *studentAgendaScheduleListerStub) Execute(
	_ context.Context,
	_ application.Principal,
) ([]application.StudentScheduleSlot, error) {
	s.calls++
	return s.slots, s.err
}

func TestStudentAgendaHTTPReturnsEventsAndHomework(t *testing.T) {
	startsAt := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	createdAt := startsAt.Add(-24 * time.Hour)
	service := &studentAgendaListerStub{agenda: application.StudentAgenda{
		Events: []application.StudentAgendaEvent{{
			ID:        httpTestCourseID,
			Type:      "assessment",
			ClassID:   httpTestClassID,
			Kind:      "test",
			Subject:   "Maths",
			Title:     "Chapitres 3 et 4",
			StartsAt:  startsAt,
			CreatedAt: createdAt,
			Topics:    []application.StudentAgendaTopic{{Title: "Chapitre 3"}},
		}},
		Homework: []application.StudentAgendaHomework{{
			ID:      httpTestClassID,
			ClassID: httpTestClassID,
			Subject: "Maths",
			Title:   "Exercice 12",
			DueAt:   startsAt,
			Done:    false,
		}},
	}}
	handler, err := NewStudentAgendaHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	to := from.Add(7 * 24 * time.Hour)
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/students/me/agenda?from="+from.Format(time.RFC3339)+"&to="+to.Format(time.RFC3339),
		nil,
	)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var body struct {
		Events   []map[string]any `json:"events"`
		Homework []map[string]any `json:"homework"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusOK ||
		len(body.Events) != 1 ||
		len(body.Homework) != 1 ||
		body.Events[0]["type"] != "assessment" ||
		body.Events[0]["class_id"] != httpTestClassID ||
		body.Events[0]["kind"] != "test" ||
		body.Homework[0]["title"] != "Exercice 12" ||
		body.Homework[0]["class_id"] != httpTestClassID ||
		service.calls != 1 ||
		!service.from.Equal(from) ||
		!service.to.Equal(to) {
		t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
	}
}

func TestStudentAgendaHTTPReturnsISOWeekForFlutter(t *testing.T) {
	location := time.FixedZone("Africa/Brazzaville", 3600)
	scheduledAt := time.Date(2026, 11, 20, 8, 0, 0, 0, location)
	assignedAt := time.Date(2026, 11, 18, 8, 0, 0, 0, location)
	noteStartsAt := time.Date(2026, 11, 17, 9, 15, 0, 0, location)
	notePublishedAt := noteStartsAt.Add(-time.Hour)
	noteExpiresAt := noteStartsAt.Add(7 * 24 * time.Hour)
	agenda := &studentAgendaListerStub{agenda: application.StudentAgenda{
		Events: []application.StudentAgendaEvent{
			{
				ID:        httpTestCourseID,
				Type:      "assessment",
				ClassID:   httpTestClassID,
				Subject:   "Mathématiques",
				Title:     "Contrôle",
				Summary:   "Chapitres 3 et 4",
				Material:  "Calculatrice",
				StartsAt:  scheduledAt,
				CreatedAt: assignedAt,
				Topics: []application.StudentAgendaTopic{{
					Title:     "Chapitre 3",
					Detail:    "À réviser",
					ChapterID: httpTestClassID,
				}},
			},
			{
				ID:          "00000000-0000-4000-8000-000000000001",
				Type:        "announcement",
				ClassIDs:    []string{httpTestClassID},
				Kind:        "late",
				Subject:     "Mathématiques",
				TeacherName: "Mme Malonga",
				Title:       "Je serai en retard",
				Body:        "J’arrive dans 15 minutes.",
				StartsAt:    noteStartsAt,
				CreatedAt:   notePublishedAt,
				ExpiresAt:   &noteExpiresAt,
			},
			{
				ID:          "00000000-0000-4000-8000-000000000002",
				Type:        "announcement",
				ClassIDs:    []string{},
				Kind:        "homework",
				Subject:     "Mathématiques",
				TeacherName: "Mme Malonga",
				Title:       "Devoir",
				Body:        "Lire le chapitre 2.",
				StartsAt:    noteStartsAt,
				CreatedAt:   notePublishedAt,
			},
		},
		Homework: []application.StudentAgendaHomework{{
			ID:           httpTestClassID,
			ClassID:      httpTestClassID,
			Subject:      "Mathématiques",
			Title:        "Exercice 12",
			Instructions: "Questions 1 à 3",
			AssignedAt:   assignedAt,
			DueAt:        scheduledAt,
		}},
	}}
	schedule := &studentAgendaScheduleListerStub{slots: []application.StudentScheduleSlot{
		{
			Weekday: 1,
			Time:    "8h – 10h",
			Subject: "Mathématiques",
			Room:    "B12",
		},
		{
			Weekday: 7,
			Time:    "9h – 10h",
			Subject: "Histoire",
			Room:    "A01",
		},
	}}
	handler, err := NewStudentAgendaHandlerWithSchedule(agenda, schedule, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/agenda?week=2026-W47", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var body struct {
		Label string `json:"label"`
		Days  [][]struct {
			Time    string `json:"time"`
			Subject string `json:"subject"`
			Room    string `json:"room"`
		} `json:"days"`
		Homework []struct {
			ClassID string `json:"class_id"`
			DueAt   string `json:"due_at"`
			GivenOn string `json:"given_on"`
		} `json:"homework"`
		Tests []struct {
			ClassID string `json:"class_id"`
			Title   string `json:"title"`
			When    string `json:"when"`
			Topics  []struct {
				ChapterID string `json:"chapter_id"`
			} `json:"topics"`
		} `json:"tests"`
		Announcements []struct {
			ClassIDs    []string `json:"class_ids"`
			ID          string   `json:"id"`
			Kind        string   `json:"kind"`
			Title       string   `json:"title"`
			Body        string   `json:"body"`
			Subject     string   `json:"subject"`
			TeacherName string   `json:"teacher_name"`
			StartsAt    string   `json:"starts_at"`
			PublishedAt string   `json:"published_at"`
			ExpiresAt   *string  `json:"expires_at"`
		} `json:"announcements"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	wantFrom, wantTo, valid := studentAgendaWeekRange("2026-W47")
	if response.Code != stdhttp.StatusOK ||
		agenda.calls != 1 ||
		schedule.calls != 1 ||
		!agenda.from.Equal(wantFrom) ||
		!agenda.to.Equal(wantTo) ||
		body.Label != "Semaine du 16 au 22 nov." ||
		len(body.Days) != 7 ||
		len(body.Days[0]) != 1 ||
		body.Days[0][0].Time != "8h – 10h" ||
		body.Days[0][0].Subject != "Mathématiques" ||
		len(body.Days[6]) != 1 ||
		body.Days[6][0].Subject != "Histoire" ||
		len(body.Homework) != 1 ||
		body.Homework[0].ClassID != httpTestClassID ||
		body.Homework[0].DueAt != "2026-11-20" ||
		body.Homework[0].GivenOn != "Donné le Mer. 18 nov." ||
		len(body.Tests) != 1 ||
		body.Tests[0].ClassID != httpTestClassID ||
		body.Tests[0].Title != "Contrôle" ||
		body.Tests[0].When != "Ven. 20 nov. · 8h" ||
		len(body.Tests[0].Topics) != 1 ||
		body.Tests[0].Topics[0].ChapterID != httpTestClassID ||
		len(body.Announcements) != 2 ||
		len(body.Announcements[0].ClassIDs) != 1 ||
		body.Announcements[0].ClassIDs[0] != httpTestClassID ||
		body.Announcements[1].ClassIDs == nil ||
		len(body.Announcements[1].ClassIDs) != 0 ||
		body.Announcements[0].Kind != "late" ||
		body.Announcements[0].Title != "Je serai en retard" ||
		body.Announcements[0].Body != "J’arrive dans 15 minutes." ||
		body.Announcements[0].Subject != "Mathématiques" ||
		body.Announcements[0].TeacherName != "Mme Malonga" ||
		body.Announcements[0].PublishedAt != notePublishedAt.Format(time.RFC3339Nano) ||
		body.Announcements[0].ExpiresAt == nil ||
		*body.Announcements[0].ExpiresAt != noteExpiresAt.Format(time.RFC3339Nano) ||
		body.Announcements[1].Kind != "homework" ||
		body.Announcements[1].ExpiresAt != nil ||
		!valid {
		t.Fatalf("réponse semaine ISO inattendue: %d %s", response.Code, response.Body.String())
	}
}

func TestStudentAgendaHTTPRejectsInvalidDateRange(t *testing.T) {
	service := &studentAgendaListerStub{}
	handler, err := NewStudentAgendaHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/students/me/agenda?from=invalid&to=2026-11-23T00:00:00Z",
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
		t.Fatalf("réponse inattendue: %d %s", response.Code, response.Body.String())
	}
}

func TestStudentAgendaHTTPRejectsInvalidISOWeek(t *testing.T) {
	service := &studentAgendaListerStub{}
	schedule := &studentAgendaScheduleListerStub{}
	handler, err := NewStudentAgendaHandlerWithSchedule(service, schedule, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/agenda?week=2027-W53", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusBadRequest || service.calls != 0 || schedule.calls != 0 {
		t.Fatalf("semaine ISO invalide acceptée: %d %s", response.Code, response.Body.String())
	}
}

type studentHomeworkStatusWriterStub struct {
	homeworkID string
	done       bool
	calls      int
	err        error
}

func (s *studentHomeworkStatusWriterStub) Execute(
	_ context.Context,
	_ application.Principal,
	homeworkID string,
	done bool,
) error {
	s.calls++
	s.homeworkID = homeworkID
	s.done = done
	return s.err
}

func TestStudentHomeworkStatusHTTPStoresOwnCompletion(t *testing.T) {
	service := &studentHomeworkStatusWriterStub{}
	handler, err := NewStudentHomeworkStatusHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPatch,
		"/api/v1/students/me/homework/"+httpTestClassID,
		strings.NewReader(`{"done":true}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("homeworkId", httpTestClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusNoContent ||
		service.calls != 1 ||
		service.homeworkID != httpTestClassID ||
		!service.done {
		t.Fatalf("mise à jour inattendue: %d %s %+v", response.Code, response.Body.String(), service)
	}
}

type teacherAssessmentCreatorStub struct {
	input application.TeacherAssessmentInput
	calls int
}

func (s *teacherAssessmentCreatorStub) Execute(
	_ context.Context,
	_ application.Principal,
	input application.TeacherAssessmentInput,
) (string, error) {
	s.calls++
	s.input = input
	return httpTestCourseID, nil
}

func TestTeacherAssessmentHTTPParsesTopicsAndDate(t *testing.T) {
	service := &teacherAssessmentCreatorStub{}
	handler, err := NewTeacherAssessmentHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/"+httpTestClassID+"/subjects/"+httpTestCourseID+"/assessments",
		strings.NewReader(`{"title":"Contrôle","scheduled_at":"2026-11-20T08:00:00Z","topics":[{"title":"Chapitre 3"}]}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpTestClassID)
	routeContext.URLParams.Add("subjectId", httpTestCourseID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated ||
		service.calls != 1 ||
		service.input.Title != "Contrôle" ||
		len(service.input.Topics) != 1 ||
		!service.input.ScheduledAt.Equal(time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("création inattendue: %d %s %+v", response.Code, response.Body.String(), service)
	}
}

type teacherAnnouncementCreatorStub struct {
	input application.TeacherAnnouncementInput
	calls int
}

func (s *teacherAnnouncementCreatorStub) Execute(
	_ context.Context,
	_ application.Principal,
	input application.TeacherAnnouncementInput,
) (string, error) {
	s.calls++
	s.input = input
	return httpTestCourseID, nil
}

func TestTeacherAnnouncementHTTPParsesRecipientsAndDuration(t *testing.T) {
	service := &teacherAnnouncementCreatorStub{}
	handler, err := NewTeacherAnnouncementHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/"+httpTestClassID+"/announcements",
		strings.NewReader(`{"subject_id":"`+httpTestCourseID+`","kind":"late","title":"Je serai en retard","body":"J'arrive bientôt.","target_students":false,"target_parents":true,"duration_hours":168}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpTestClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated ||
		service.calls != 1 ||
		service.input.Kind != "late" ||
		service.input.SubjectID != httpTestCourseID ||
		service.input.ToStudents ||
		!service.input.ToParents ||
		service.input.DisplayDurationHours != 168 {
		t.Fatalf("création inattendue: %d %s %+v", response.Code, response.Body.String(), service)
	}
}

func TestTeacherAnnouncementHTTPDefaultsLegacyRecipientsAndDuration(t *testing.T) {
	service := &teacherAnnouncementCreatorStub{}
	handler, err := NewTeacherAnnouncementHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/classes/"+httpTestClassID+"/announcements",
		strings.NewReader(`{"subject_id":"`+httpTestCourseID+`","kind":"general","title":"Info","body":"Texte"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpTestClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated ||
		!service.input.ToStudents ||
		service.input.ToParents ||
		service.input.DisplayDurationHours != 24 {
		t.Fatalf("valeurs par défaut inattendues: %d %s %+v", response.Code, response.Body.String(), service)
	}
}
