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

type teacherClassDocumentSharingServiceStub struct {
	settings application.TeacherClassDocumentSharingSettings
	classID  string
	reads    int
	saves    int
}

func (s *teacherClassDocumentSharingServiceStub) Read(
	_ context.Context,
	_ application.Principal,
	classID string,
) (application.TeacherClassDocumentSharingSettings, error) {
	s.reads++
	s.classID = classID
	return s.settings, nil
}

func (s *teacherClassDocumentSharingServiceStub) Save(
	_ context.Context,
	_ application.Principal,
	classID string,
	settings application.TeacherClassDocumentSharingSettings,
) error {
	s.saves++
	s.classID = classID
	s.settings = settings
	return nil
}

func TestTeacherClassDocumentSharingSettingsGETReturnsContract(t *testing.T) {
	subjectID := httpTestCourseID
	service := &teacherClassDocumentSharingServiceStub{
		settings: application.TeacherClassDocumentSharingSettings{
			SubjectID:      &subjectID,
			Message:        "À lire avant le cours.",
			TargetStudents: true,
			TargetStudentIDs: []string{
				"c1b2c3d4-e5f6-4711-8910-111213141516",
			},
			TargetParents: false,
			DurationHours: intPointer(48),
		},
	}
	handler, err := NewTeacherClassDocumentSharingSettingsHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, newTeacherClassDocumentSharingRequest(t,
		stdhttp.MethodGet,
		"",
	))

	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusOK || service.reads != 1 ||
		service.classID != httpTestClassID || body["subject_id"] != subjectID ||
		body["message"] != "À lire avant le cours." ||
		body["target_students"] != true || body["target_parents"] != false ||
		len(body["target_student_ids"].([]any)) != 1 ||
		body["target_student_ids"].([]any)[0] != "c1b2c3d4-e5f6-4711-8910-111213141516" ||
		body["duration_hours"] != float64(48) {
		t.Fatalf("réponse inattendue: status=%d body=%s service=%+v",
			response.Code, response.Body.String(), service)
	}
	service.settings.DurationHours = nil
	indefiniteResponse := httptest.NewRecorder()
	handler.ServeHTTP(indefiniteResponse, newTeacherClassDocumentSharingRequest(t,
		stdhttp.MethodGet,
		"",
	))
	var indefiniteBody map[string]any
	if err := json.Unmarshal(indefiniteResponse.Body.Bytes(), &indefiniteBody); err != nil {
		t.Fatal(err)
	}
	if indefiniteResponse.Code != stdhttp.StatusOK ||
		indefiniteBody["duration_hours"] != nil {
		t.Fatalf("durée indéterminée absente de la réponse: status=%d body=%s",
			indefiniteResponse.Code, indefiniteResponse.Body.String())
	}
}

func TestTeacherClassDocumentSharingSettingsPUTSavesPreferences(t *testing.T) {
	service := &teacherClassDocumentSharingServiceStub{}
	handler, err := NewTeacherClassDocumentSharingSettingsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, newTeacherClassDocumentSharingRequest(t,
		stdhttp.MethodPut,
		`{"subject_id":null,"message":"À lire avant le cours.","target_students":true,"target_student_ids":["c1b2c3d4-e5f6-4711-8910-111213141516"],"target_parents":false,"duration_hours":168}`,
	))
	if response.Code != stdhttp.StatusNoContent || service.saves != 1 ||
		service.classID != httpTestClassID || service.settings.SubjectID != nil ||
		service.settings.Message != "À lire avant le cours." ||
		!service.settings.TargetStudents || service.settings.TargetParents ||
		len(service.settings.TargetStudentIDs) != 1 ||
		service.settings.TargetStudentIDs[0] != "c1b2c3d4-e5f6-4711-8910-111213141516" ||
		service.settings.DurationHours == nil ||
		*service.settings.DurationHours != 168 {
		t.Fatalf("enregistrement inattendu: status=%d body=%s service=%+v",
			response.Code, response.Body.String(), service)
	}
	legacyResponse := httptest.NewRecorder()
	handler.ServeHTTP(legacyResponse, newTeacherClassDocumentSharingRequest(t,
		stdhttp.MethodPut,
		`{"subject_id":null,"target_students":true,"target_parents":false,"duration_hours":24}`,
	))
	if legacyResponse.Code != stdhttp.StatusNoContent || service.settings.Message != "" {
		t.Fatalf("ancien client sans message refusé: status=%d body=%s service=%+v",
			legacyResponse.Code, legacyResponse.Body.String(), service)
	}
	indefiniteResponse := httptest.NewRecorder()
	handler.ServeHTTP(indefiniteResponse, newTeacherClassDocumentSharingRequest(t,
		stdhttp.MethodPut,
		`{"subject_id":null,"target_students":true,"target_parents":false,"duration_hours":null}`,
	))
	if indefiniteResponse.Code != stdhttp.StatusNoContent ||
		service.settings.DurationHours != nil {
		t.Fatalf("durée indéterminée refusée: status=%d body=%s service=%+v",
			indefiniteResponse.Code, indefiniteResponse.Body.String(), service)
	}
}

func intPointer(value int) *int {
	return &value
}

func TestTeacherClassDocumentSharingSettingsPUTRequiresEveryField(t *testing.T) {
	service := &teacherClassDocumentSharingServiceStub{}
	handler, err := NewTeacherClassDocumentSharingSettingsHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{}`,
		`{"subject_id":null,"target_students":true,"target_parents":false}`,
		`{"subject_id":null,"target_students":true,"target_parents":false,"duration_hours":24,"extra":1}`,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, newTeacherClassDocumentSharingRequest(t, stdhttp.MethodPut, body))
		if response.Code != stdhttp.StatusBadRequest {
			t.Fatalf("corps invalide accepté (%s): %d %s", body, response.Code, response.Body.String())
		}
	}
	if service.saves != 0 {
		t.Fatalf("service appelé pour des corps incomplets: %d", service.saves)
	}
}

func newTeacherClassDocumentSharingRequest(t *testing.T, method, body string) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(method,
		"/api/v1/teachers/classes/"+httpTestClassID+"/documents/sharing-settings",
		strings.NewReader(body))
	if method == stdhttp.MethodPut {
		request.Header.Set("Content-Type", "application/json")
	}
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("classId", httpTestClassID)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}
