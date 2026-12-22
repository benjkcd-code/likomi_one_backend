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

const httpDetailClassID = "aa111111-1111-4111-8111-111111111111"

type classDetailStub struct {
	detail application.TeacherClassDetail
	err    error
	class  string
}

func (s *classDetailStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID string,
) (application.TeacherClassDetail, error) {
	s.class = classID
	return s.detail, s.err
}

func TestTeacherClassDetailHTTPRendLeDetailComplet(t *testing.T) {
	salle := "B12"
	horaire := "lun. 8h – 10h"
	prochain := "lun. 17 nov. · 8h – 10h"
	scheduledOn := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	service := &classDetailStub{detail: application.TeacherClassDetail{
		ID:           httpDetailClassID,
		Name:         "3e B",
		Level:        "3e",
		SchoolName:   "Collège Bo-yekoli",
		StudentCount: 0,
		Subject:      "Mathématiques",
		Room:         &salle,
		Schedule:     &horaire,
		NextLesson:   &prochain,
		Subjects: []application.ClassSubjectDetail{{
			ID:      "matiere-1",
			Name:    "Mathématiques",
			Teacher: "Ada Lovelace",
			Note:    "À réviser",
			Chapters: []application.ClassChapterDetail{
				{
					ID:        "chapitre-1",
					Title:     "Fonctions affines",
					Subtitles: []string{"1.1 Définition"},
					CompletedSubtitles: []string{
						"1.1 Définition",
					},
					CompletedSubtitlesOn: map[string]time.Time{
						"1.1 Définition": time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
					},
					ScheduledOn: &scheduledOn,
					Attachments: []application.ClassChapterAttachment{
						{ID: "document-id", Title: "Fiche", Kind: "exercice"},
					},
					Courses: []application.ClassChapterCourse{
						{ID: "course-id", Title: "Cours de biologie"},
					},
				},
			},
			Slots: []application.ClassSlotDetail{
				{Day: "lun.", Time: "8h – 10h", Room: "B12"},
			},
		}},
		Lessons: []application.ClassLessonDetail{{
			ID:       "seance-1",
			Title:    "Séance",
			StartsAt: time.Date(2026, 11, 17, 7, 0, 0, 0, time.UTC),
			EndsAt:   time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC),
			Room:     "B12",
			Chapter:  "Fonctions affines",
		}},
	}}
	handler, err := NewTeacherClassDetailHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, classDetailRequest(t))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.class != httpDetailClassID {
		t.Fatalf("classe transmise: %q", service.class)
	}

	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	for _, cle := range []string{
		"id", "name", "level", "school_name", "student_count", "male_count",
		"female_count", "join_code", "subject", "room", "schedule", "chapter",
		"next_lesson", "annual_hours", "subjects", "lessons",
	} {
		if _, existe := body[cle]; !existe {
			t.Fatalf("champ %q absent de la réponse", cle)
		}
	}
	subjects := body["subjects"].([]any)
	matiere := subjects[0].(map[string]any)
	if matiere["teacher"] != "Ada Lovelace" {
		t.Fatalf("enseignant inattendu: %v", matiere["teacher"])
	}
	if matiere["note"] != "À réviser" {
		t.Fatalf("note partagée inattendue: %v", matiere["note"])
	}
	if len(matiere["chapters"].([]any)) != 1 || len(matiere["slots"].([]any)) != 1 {
		t.Fatalf("programme ou créneaux inattendus: %+v", matiere)
	}
	chapter := matiere["chapters"].([]any)[0].(map[string]any)
	subtitles := chapter["subtitles"].([]any)
	if len(subtitles) != 1 || subtitles[0] != "1.1 Définition" {
		t.Fatalf("sous-titres du chapitre inattendus: %+v", subtitles)
	}
	completed := chapter["completed_subtitles"].([]any)
	if len(completed) != 1 || completed[0] != "1.1 Définition" {
		t.Fatalf("avancement du chapitre inattendu: %+v", completed)
	}
	completedOn := chapter["completed_subtitles_on"].(map[string]any)
	if completedOn["1.1 Définition"] != "2026-11-25" {
		t.Fatalf("date de validation inattendue: %+v", completedOn)
	}
	if chapter["scheduled_on"] != "2026-11-26" {
		t.Fatalf("date prévue inattendue: %v", chapter["scheduled_on"])
	}
	attachments := chapter["attachments"].([]any)
	if len(attachments) != 1 || attachments[0].(map[string]any)["id"] != "document-id" {
		t.Fatalf("ressources du chapitre inattendues: %+v", chapter["attachments"])
	}
	courses := chapter["courses"].([]any)
	if len(courses) != 1 || courses[0].(map[string]any)["id"] != "course-id" {
		t.Fatalf("cours du chapitre inattendus: %+v", chapter["courses"])
	}
}

func TestTeacherClassDetailHTTPRendLesChampsAbsentsEnNull(t *testing.T) {
	service := &classDetailStub{detail: application.TeacherClassDetail{
		ID:       httpDetailClassID,
		Name:     "3e B",
		Subjects: []application.ClassSubjectDetail{},
		Lessons:  []application.ClassLessonDetail{},
	}}
	handler, err := NewTeacherClassDetailHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, classDetailRequest(t))

	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	for _, cle := range []string{"join_code", "room", "schedule", "chapter", "next_lesson"} {
		if valeur, existe := body[cle]; !existe || valeur != nil {
			t.Fatalf("%q doit être explicitement null, reçu: %v", cle, valeur)
		}
	}
	if subjects, ok := body["subjects"].([]any); !ok || len(subjects) != 0 {
		t.Fatalf("les matières doivent être un tableau vide: %v", body["subjects"])
	}
}

func TestTeacherClassDetailHTTPCacheUneClasseEtrangere(t *testing.T) {
	for _, attendu := range []error{
		application.ErrTeacherCourseNotFound,
		application.ErrTeacherCourseClassNotAssigned,
	} {
		handler, err := NewTeacherClassDetailHandler(&classDetailStub{err: attendu}, nil)
		if err != nil {
			t.Fatal(err)
		}

		response := httptest.NewRecorder()
		handler(response, classDetailRequest(t))

		if response.Code != stdhttp.StatusNotFound {
			t.Fatalf("%v: statut = %d, attendu 404", attendu, response.Code)
		}
		var body map[string]string
		_ = json.Unmarshal(response.Body.Bytes(), &body)
		if body["error"] != "class_not_found" {
			t.Fatalf("%v: code = %q", attendu, body["error"])
		}
	}
}

func TestTeacherClassDetailHTTPJournaliseLaCauseInterne(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler, err := NewTeacherClassDetailHandler(
		&classDetailStub{err: errors.New("relation syllabus_chapter_courses absent")},
		logger,
	)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler(response, classDetailRequest(t))

	if response.Code != stdhttp.StatusInternalServerError {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	if !strings.Contains(logs.String(), "relation syllabus_chapter_courses absent") {
		t.Fatalf("cause interne absente du journal: %s", logs.String())
	}
}

func TestTeacherClassDetailHTTPExigeUneSession(t *testing.T) {
	handler, err := NewTeacherClassDetailHandler(&classDetailStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/teachers/classes/"+httpDetailClassID,
		nil,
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

func classDetailRequest(t *testing.T) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/teachers/classes/"+httpDetailClassID,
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
