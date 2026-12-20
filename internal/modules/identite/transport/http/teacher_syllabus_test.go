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

const (
	httpSyllabusClassID   = "aa111111-1111-4111-8111-111111111111"
	httpSyllabusSubjectID = "bb111111-1111-4111-8111-111111111111"
)

type classSyllabusSaverStub struct {
	input     application.ClassSyllabusInput
	classID   string
	subjectID string
	err       error
	calls     int
}

func (s *classSyllabusSaverStub) Execute(
	_ context.Context,
	_ application.Principal,
	classID, subjectID string,
	input application.ClassSyllabusInput,
) error {
	s.calls++
	s.classID = classID
	s.subjectID = subjectID
	s.input = input
	return s.err
}

func TestTeacherClassSyllabusSaveHTTPForwardsScheduleAndChapters(t *testing.T) {
	service := &classSyllabusSaverStub{}
	handler, err := NewTeacherClassSyllabusSaveHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := teacherSyllabusRequest(t, `{
		"slots":[
			{"day":"monday","time":"8h – 10h","room":"B12"},
			{"day":"thursday","time":"13h – 14h","room":"A01"},
			{"day":"saturday","time":"9h – 10h","room":""},
			{"day":"sunday","time":"10h – 11h","room":"A01"}
		],
		"chapters":[{"title":"Fonctions affines","page":"p. 10 – 20","note":"À revoir","subtitles":["1.1 Définition"],"completed_subtitles":["1.1 Définition"],"completed_subtitles_on":{"1.1 Définition":"2026-11-25"},"document_ids":["cc111111-1111-4111-8111-111111111111"],"course_ids":["dd111111-1111-4111-8111-111111111111"],"weekday":"thursday","scheduled_on":"2026-11-26"}]
	}`)
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusNoContent {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.calls != 1 ||
		service.classID != httpSyllabusClassID ||
		service.subjectID != httpSyllabusSubjectID {
		t.Fatalf("route IDs ou appels inattendus: %+v", service)
	}
	if len(service.input.Slots) != 4 ||
		service.input.Slots[0].Day != "monday" ||
		service.input.Slots[0].Time != "8h – 10h" ||
		service.input.Slots[0].Room != "B12" ||
		service.input.Slots[1].Day != "thursday" ||
		service.input.Slots[2].Day != "saturday" ||
		service.input.Slots[3].Day != "sunday" {
		t.Fatalf("créneaux inattendus: %+v", service.input.Slots)
	}
	if len(service.input.Chapters) != 1 ||
		service.input.Chapters[0].Title != "Fonctions affines" ||
		service.input.Chapters[0].Page != "p. 10 – 20" ||
		service.input.Chapters[0].Note != "À revoir" ||
		len(service.input.Chapters[0].Subtitles) != 1 ||
		service.input.Chapters[0].Subtitles[0] != "1.1 Définition" ||
		len(service.input.Chapters[0].CompletedSubtitles) != 1 ||
		service.input.Chapters[0].CompletedSubtitles[0] != "1.1 Définition" ||
		service.input.Chapters[0].CompletedSubtitlesOn["1.1 Définition"] != "2026-11-25" ||
		len(service.input.Chapters[0].AttachmentIDs) != 1 ||
		service.input.Chapters[0].AttachmentIDs[0] != "cc111111-1111-4111-8111-111111111111" ||
		len(service.input.Chapters[0].CourseIDs) != 1 ||
		service.input.Chapters[0].CourseIDs[0] != "dd111111-1111-4111-8111-111111111111" ||
		service.input.Chapters[0].Weekday == nil ||
		*service.input.Chapters[0].Weekday != "thursday" ||
		service.input.Chapters[0].ScheduledOn == nil ||
		*service.input.Chapters[0].ScheduledOn != "2026-11-26" {
		t.Fatalf("chapitres inattendus: %+v", service.input.Chapters)
	}
}

func TestTeacherClassSyllabusSaveHTTPMapsErrors(t *testing.T) {
	for _, test := range []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "professeur requis",
			err:        application.ErrTeacherRoleRequired,
			wantStatus: stdhttp.StatusForbidden,
			wantCode:   "teacher_role_required",
		},
		{
			name:       "matière introuvable",
			err:        application.ErrTeacherCourseNotFound,
			wantStatus: stdhttp.StatusNotFound,
			wantCode:   "subject_not_found",
		},
		{
			name:       "données invalides",
			err:        application.ErrInvalidTeacherSyllabus,
			wantStatus: stdhttp.StatusBadRequest,
			wantCode:   "invalid_request",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, err := NewTeacherClassSyllabusSaveHandler(
				&classSyllabusSaverStub{err: test.err},
				nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler(response, teacherSyllabusRequest(t, `{"slots":[],"chapters":[]}`))
			if response.Code != test.wantStatus {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.wantStatus)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["error"] != test.wantCode {
				t.Fatalf("code = %q, attendu %q", body["error"], test.wantCode)
			}
		})
	}
}

func TestTeacherClassSyllabusSaveHTTPRequiresJSONAndArrays(t *testing.T) {
	handler, err := NewTeacherClassSyllabusSaveHandler(&classSyllabusSaverStub{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{
			name:        "content type",
			contentType: "text/plain",
			body:        `{"slots":[],"chapters":[]}`,
			wantStatus:  stdhttp.StatusUnsupportedMediaType,
		},
		{
			name:        "slots manquant",
			contentType: "application/json",
			body:        `{"chapters":[]}`,
			wantStatus:  stdhttp.StatusBadRequest,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(
				stdhttp.MethodPut,
				"/api/v1/teachers/classes/"+httpSyllabusClassID+
					"/subjects/"+httpSyllabusSubjectID+"/syllabus",
				strings.NewReader(test.body),
			)
			request.Header.Set("Content-Type", test.contentType)
			routeContext := chi.NewRouteContext()
			routeContext.URLParams.Add("classId", httpSyllabusClassID)
			routeContext.URLParams.Add("subjectId", httpSyllabusSubjectID)
			request = request.WithContext(context.WithValue(
				request.Context(),
				chi.RouteCtxKey,
				routeContext,
			))
			request = request.WithContext(context.WithValue(
				request.Context(),
				principalContextKey{},
				teacherTestPrincipal(t),
			))
			response := httptest.NewRecorder()
			handler(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.wantStatus)
			}
		})
	}
}

func teacherSyllabusRequest(t *testing.T, body string) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		stdhttp.MethodPut,
		"/api/v1/teachers/classes/"+httpSyllabusClassID+
			"/subjects/"+httpSyllabusSubjectID+"/syllabus",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpSyllabusClassID)
	routeContext.URLParams.Add("subjectId", httpSyllabusSubjectID)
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
