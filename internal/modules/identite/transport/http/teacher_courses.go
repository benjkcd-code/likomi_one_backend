package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const maxTeacherCourseBody = 512 << 10

type teacherCourseReader interface {
	Execute(context.Context, application.Principal) ([]application.TeacherCourse, error)
}

type teacherCourseSaver interface {
	Execute(context.Context, application.Principal, string, application.TeacherCourseInput) (application.TeacherCourse, error)
}

type teacherCourseBlockPayload struct {
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Attachment string `json:"attachment"`
	Answer     string `json:"answer"`
}

type teacherCourseSectionPayload struct {
	Title  string                      `json:"title"`
	Blocks []teacherCourseBlockPayload `json:"blocks"`
}

type teacherCourseCreateRequest struct {
	ClassID   string                        `json:"class_id"`
	Title     string                        `json:"title"`
	Validated bool                          `json:"validated"`
	Sections  []teacherCourseSectionPayload `json:"sections"`
	SourceIDs []string                      `json:"source_ids"`
}

type teacherCourseUpdateRequest struct {
	ClassID   string                        `json:"class_id"`
	Title     string                        `json:"title"`
	Validated bool                          `json:"validated"`
	Sections  []teacherCourseSectionPayload `json:"sections"`
	SourceIDs []string                      `json:"source_ids"`
}

type teacherCourseBlockResponse struct {
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Attachment string `json:"attachment"`
	Answer     string `json:"answer"`
}

type teacherCourseSectionResponse struct {
	Title  string                       `json:"title"`
	Blocks []teacherCourseBlockResponse `json:"blocks"`
}

type teacherCourseResponse struct {
	ID        string                         `json:"id"`
	ClassID   string                         `json:"class_id"`
	Title     string                         `json:"title"`
	Status    string                         `json:"status"`
	Sections  []teacherCourseSectionResponse `json:"sections"`
	SourceIDs []string                       `json:"source_ids"`
}

type teacherCoursesResponse struct {
	Courses []teacherCourseResponse `json:"courses"`
}

// NewTeacherCoursesHandler liste les cours préparés par le professeur connecté.
func NewTeacherCoursesHandler(service teacherCourseReader, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des cours professeur est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		courses, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case err != nil:
			logger.Error("lecture des cours professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "courses_unavailable")
			return
		}

		response := teacherCoursesResponse{
			Courses: make([]teacherCourseResponse, 0, len(courses)),
		}
		for _, course := range courses {
			response.Courses = append(response.Courses, teacherCourseResponseFrom(course))
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

// NewTeacherCourseSaveHandler crée un cours (POST) ou remplace un cours
// existant du professeur (PUT /{courseId}).
func NewTeacherCourseSaveHandler(service teacherCourseSaver, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur de cours professeur est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}

		courseID := chi.URLParam(r, "courseId")
		var input application.TeacherCourseInput
		if courseID == "" {
			var request teacherCourseCreateRequest
			if !decodeTeacherCourseBody(w, r, &request) {
				return
			}
			input = application.TeacherCourseInput{
				ClassID:   request.ClassID,
				Title:     request.Title,
				Validated: request.Validated,
				Sections:  teacherCourseSections(request.Sections),
				SourceIDs: request.SourceIDs,
			}
		} else {
			var request teacherCourseUpdateRequest
			if !decodeTeacherCourseBody(w, r, &request) {
				return
			}
			input = application.TeacherCourseInput{
				ClassID:   request.ClassID,
				Title:     request.Title,
				Validated: request.Validated,
				Sections:  teacherCourseSections(request.Sections),
				SourceIDs: request.SourceIDs,
			}
		}

		course, err := service.Execute(r.Context(), principal, courseID, input)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrInvalidTeacherCourse):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		case errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
			writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
			return
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "course_not_found")
			return
		case err != nil:
			logger.Error("enregistrement du cours professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "course_save_failed")
			return
		}

		status := stdhttp.StatusCreated
		if courseID != "" {
			status = stdhttp.StatusOK
		}
		writeTeacherJSON(w, status, teacherCourseResponseFrom(course))
	}, nil
}

func teacherCourseSections(payload []teacherCourseSectionPayload) []application.CourseSection {
	sections := make([]application.CourseSection, 0, len(payload))
	for _, section := range payload {
		blocks := make([]application.CourseBlock, 0, len(section.Blocks))
		for _, block := range section.Blocks {
			blocks = append(blocks, application.CourseBlock{
				Kind:       block.Kind,
				Text:       block.Text,
				Attachment: block.Attachment,
				Answer:     block.Answer,
			})
		}
		sections = append(sections, application.CourseSection{
			Title:  section.Title,
			Blocks: blocks,
		})
	}
	return sections
}

func decodeTeacherCourseBody(w stdhttp.ResponseWriter, r *stdhttp.Request, target any) bool {
	r.Body = stdhttp.MaxBytesReader(w, r.Body, maxTeacherCourseBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func teacherCourseResponseFrom(course application.TeacherCourse) teacherCourseResponse {
	status := "draft"
	if course.Validated {
		status = "published"
	}
	response := teacherCourseResponse{
		ID:        course.ID,
		ClassID:   course.ClassID,
		Title:     course.Title,
		Status:    status,
		Sections:  make([]teacherCourseSectionResponse, 0, len(course.Sections)),
		SourceIDs: append([]string{}, course.SourceIDs...),
	}
	for _, section := range course.Sections {
		sectionResponse := teacherCourseSectionResponse{
			Title:  section.Title,
			Blocks: make([]teacherCourseBlockResponse, 0, len(section.Blocks)),
		}
		for _, block := range section.Blocks {
			sectionResponse.Blocks = append(sectionResponse.Blocks, teacherCourseBlockResponse{
				Kind:       block.Kind,
				Text:       block.Text,
				Attachment: block.Attachment,
				Answer:     block.Answer,
			})
		}
		response.Sections = append(response.Sections, sectionResponse)
	}
	return response
}

func writeTeacherJSON(w stdhttp.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
