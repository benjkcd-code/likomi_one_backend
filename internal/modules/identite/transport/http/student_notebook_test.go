package http

import (
	"context"
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentNotebookReaderStub struct {
	notebook application.StudentNotebook
	err      error
	calls    int
}

func (s *studentNotebookReaderStub) Execute(
	_ context.Context,
	_ application.Principal,
) (application.StudentNotebook, error) {
	s.calls++
	return s.notebook, s.err
}

type studentChapterDocumentLinkStub struct {
	link       string
	chapterID  string
	documentID string
	err        error
}

func (s *studentChapterDocumentLinkStub) StudentChapterDocumentLink(
	_ context.Context,
	_ application.Principal,
	chapterID string,
	documentID string,
) (string, time.Time, error) {
	s.chapterID = chapterID
	s.documentID = documentID
	return s.link, time.Now().Add(time.Hour), s.err
}

func TestStudentNotebookHTTPReturnsClassAndSubjects(t *testing.T) {
	weekday := int16(4)
	scheduledOn := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	service := &studentNotebookReaderStub{notebook: application.StudentNotebook{
		Profile: application.StudentNotebookProfile{
			FirstName: "Awa",
			LastName:  "Mabiala",
			Phone:     "+242060000007",
			Email:     "awa@example.test",
			BirthDate: "2010-03-12",
		},
		ClassName:  "3e B",
		ClassLevel: "3e",
		SchoolName: "Lycée test",
		Access:     application.StudentNotebookAccessFull,
		Classes: []application.StudentNotebookClass{{
			ID:         httpTestClassID,
			Name:       "3e B",
			Level:      "3e",
			SchoolName: "Lycée test",
			Access:     application.StudentNotebookAccessFull,
		}},
		Subjects: []application.StudentNotebookSubject{{
			ID:        httpTestCourseID,
			ClassID:   httpTestClassID,
			ClassName: "3e B",
			Name:      "Mathématiques",
			Teacher:   "Ada Lovelace",
			Chapters: []application.StudentNotebookChapter{{
				ID:                   "chapter-1",
				Title:                "Fonctions affines",
				Weekday:              &weekday,
				ScheduledOn:          &scheduledOn,
				Subchapters:          []string{"Définition"},
				CompletedSubchapters: []string{"Définition"},
				CompletedSubchapterDates: map[string]time.Time{
					"Définition": time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
				},
				Courses: []application.StudentNotebookCourse{{
					ID:      "course-1",
					Title:   "Cours sur les fonctions affines",
					Content: "Une fonction affine s'écrit f(x) = ax + b.",
					Summary: "Forme f(x) = ax + b.",
					Sections: []application.CourseSection{{
						Title: "Définition",
						Blocks: []application.CourseBlock{{
							Kind: "paragraph",
							Text: "Une fonction affine s'écrit f(x) = ax + b.",
						}},
					}},
				}},
				Documents: []application.StudentNotebookDocument{{
					ID:       "document-1",
					Title:    "Fiche de révision",
					FileName: "fractions.pdf",
					MimeType: "application/pdf",
				}},
			}},
		}},
	}}
	handler, err := NewStudentNotebookHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/notebook", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	var body struct {
		Today   string `json:"today"`
		Profile struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Phone     string `json:"phone"`
			Email     string `json:"email"`
			BirthDate string `json:"birth_date"`
		} `json:"profile"`
		ClassName  string `json:"class_name"`
		ClassLevel string `json:"class_level"`
		SchoolName string `json:"school_name"`
		Access     string `json:"access"`
		Classes    []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Level      string `json:"level"`
			SchoolName string `json:"school_name"`
			Access     string `json:"access"`
		} `json:"classes"`
		Subjects []struct {
			ID        string `json:"id"`
			ClassID   string `json:"class_id"`
			ClassName string `json:"class_name"`
			Subject   string `json:"subject"`
			Teacher   string `json:"teacher"`
			Chapters  []struct {
				ID                       string            `json:"id"`
				Title                    string            `json:"title"`
				Weekday                  *int16            `json:"weekday"`
				ScheduledOn              *string           `json:"scheduled_on"`
				Subchapters              []string          `json:"subchapters"`
				CompletedSubchapters     []string          `json:"completed_subchapters"`
				CompletedSubchapterDates map[string]string `json:"completed_subchapter_dates"`
				Courses                  []struct {
					ID       string `json:"id"`
					Title    string `json:"title"`
					Content  string `json:"content"`
					Summary  string `json:"summary"`
					Sections []struct {
						Title  string `json:"title"`
						Blocks []struct {
							Kind       string `json:"kind"`
							Text       string `json:"text"`
							Attachment string `json:"attachment"`
						} `json:"blocks"`
					} `json:"sections"`
				} `json:"courses"`
				Documents []struct {
					ID       string `json:"id"`
					Title    string `json:"title"`
					FileName string `json:"file_name"`
					MimeType string `json:"mime_type"`
				} `json:"documents"`
			} `json:"chapters"`
		} `json:"subjects"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != stdhttp.StatusOK ||
		service.calls != 1 ||
		body.Today == "" ||
		body.Profile.FirstName != "Awa" ||
		body.Profile.LastName != "Mabiala" ||
		body.Profile.Phone != "+242060000007" ||
		body.Profile.Email != "awa@example.test" ||
		body.Profile.BirthDate != "2010-03-12" ||
		body.ClassName != "3e B" ||
		body.ClassLevel != "3e" ||
		body.SchoolName != "Lycée test" ||
		body.Access != application.StudentNotebookAccessFull ||
		len(body.Classes) != 1 ||
		body.Classes[0].ID != httpTestClassID ||
		body.Classes[0].Name != "3e B" ||
		body.Classes[0].Access != application.StudentNotebookAccessFull ||
		len(body.Subjects) != 1 ||
		body.Subjects[0].ID != httpTestCourseID ||
		body.Subjects[0].ClassID != httpTestClassID ||
		body.Subjects[0].ClassName != "3e B" ||
		body.Subjects[0].Subject != "Mathématiques" ||
		body.Subjects[0].Teacher != "Ada Lovelace" ||
		len(body.Subjects[0].Chapters) != 1 ||
		body.Subjects[0].Chapters[0].ID != "chapter-1" ||
		body.Subjects[0].Chapters[0].Title != "Fonctions affines" ||
		body.Subjects[0].Chapters[0].Weekday == nil ||
		*body.Subjects[0].Chapters[0].Weekday != weekday ||
		body.Subjects[0].Chapters[0].ScheduledOn == nil ||
		*body.Subjects[0].Chapters[0].ScheduledOn != "2026-11-26" ||
		len(body.Subjects[0].Chapters[0].Subchapters) != 1 ||
		body.Subjects[0].Chapters[0].Subchapters[0] != "Définition" ||
		len(body.Subjects[0].Chapters[0].CompletedSubchapters) != 1 ||
		body.Subjects[0].Chapters[0].CompletedSubchapters[0] != "Définition" ||
		body.Subjects[0].Chapters[0].CompletedSubchapterDates["Définition"] != "2026-11-25" ||
		len(body.Subjects[0].Chapters[0].Courses) != 1 ||
		body.Subjects[0].Chapters[0].Courses[0].ID != "course-1" ||
		body.Subjects[0].Chapters[0].Courses[0].Summary != "Forme f(x) = ax + b." ||
		len(body.Subjects[0].Chapters[0].Courses[0].Sections) != 1 ||
		body.Subjects[0].Chapters[0].Courses[0].Sections[0].Blocks[0].Text !=
			"Une fonction affine s'écrit f(x) = ax + b." ||
		len(body.Subjects[0].Chapters[0].Documents) != 1 ||
		body.Subjects[0].Chapters[0].Documents[0].ID != "document-1" ||
		body.Subjects[0].Chapters[0].Documents[0].Title != "Fiche de révision" ||
		body.Subjects[0].Chapters[0].Documents[0].FileName != "fractions.pdf" ||
		body.Subjects[0].Chapters[0].Documents[0].MimeType != "application/pdf" {
		t.Fatalf("réponse cahier inattendue: %d %s", response.Code, response.Body.String())
	}
}

func TestStudentChapterDocumentHandlerRedirectsToAuthorizedFile(t *testing.T) {
	service := &studentChapterDocumentLinkStub{link: "https://storage.example.test/signed-file"}
	handler, err := NewStudentChapterDocumentLinkHandler(service, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Get(
		"/api/v1/students/me/chapters/{chapterId}/documents/{documentId}",
		handler,
	)
	request := httptest.NewRequest(
		stdhttp.MethodGet,
		"/api/v1/students/me/chapters/chapter-1/documents/document-1",
		nil,
	)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		studentTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusTemporaryRedirect ||
		response.Header().Get("Location") != service.link ||
		service.chapterID != "chapter-1" ||
		service.documentID != "document-1" {
		t.Fatalf("redirection inattendue: code=%d location=%q chapitre=%q document=%q",
			response.Code, response.Header().Get("Location"), service.chapterID, service.documentID)
	}
}

func TestStudentNotebookHTTPRequiresStudentPrincipal(t *testing.T) {
	service := &studentNotebookReaderStub{err: application.ErrStudentRoleRequired}
	handler, err := NewStudentNotebookHandler(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/students/me/notebook", nil)
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusForbidden || service.calls != 1 {
		t.Fatalf("rôle non élève accepté: %d %s", response.Code, response.Body.String())
	}
}
