package http

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassSyllabusSaver interface {
	Execute(
		context.Context,
		application.Principal,
		string,
		string,
		application.ClassSyllabusInput,
	) error
}

type syllabusSlotPayload struct {
	Day  string `json:"day"`
	Time string `json:"time"`
	Room string `json:"room"`
}

type syllabusChapterPayload struct {
	Title                string            `json:"title"`
	Page                 string            `json:"page"`
	Note                 string            `json:"note"`
	Subtitles            []string          `json:"subtitles"`
	CompletedSubtitles   []string          `json:"completed_subtitles"`
	CompletedSubtitlesOn map[string]string `json:"completed_subtitles_on"`
	DocumentIDs          []string          `json:"document_ids"`
	CourseIDs            []string          `json:"course_ids"`
	Weekday              *string           `json:"weekday"`
	ScheduledOn          *string           `json:"scheduled_on"`
}

type teacherClassSyllabusRequest struct {
	Slots    []syllabusSlotPayload    `json:"slots"`
	Chapters []syllabusChapterPayload `json:"chapters"`
}

func NewTeacherClassSyllabusSaveHandler(
	service teacherClassSyllabusSaver,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur de syllabus est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if !isJSONRequest(r) {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		var request teacherClassSyllabusRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		if request.Slots == nil || request.Chapters == nil {
			logger.Warn("requête de syllabus invalide", "field", "slots_or_chapters")
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}

		input := application.ClassSyllabusInput{
			Slots:    make([]application.ClassScheduleSlotInput, 0, len(request.Slots)),
			Chapters: make([]application.SyllabusChapterInput, 0, len(request.Chapters)),
		}
		for _, slot := range request.Slots {
			input.Slots = append(input.Slots, application.ClassScheduleSlotInput{
				Day:  slot.Day,
				Time: slot.Time,
				Room: slot.Room,
			})
		}
		for _, chapter := range request.Chapters {
			input.Chapters = append(input.Chapters, application.SyllabusChapterInput{
				Title:                chapter.Title,
				Page:                 chapter.Page,
				Note:                 chapter.Note,
				Subtitles:            chapter.Subtitles,
				CompletedSubtitles:   chapter.CompletedSubtitles,
				CompletedSubtitlesOn: chapter.CompletedSubtitlesOn,
				AttachmentIDs:        chapter.DocumentIDs,
				CourseIDs:            chapter.CourseIDs,
				Weekday:              chapter.Weekday,
				ScheduledOn:          chapter.ScheduledOn,
			})
		}

		err := service.Execute(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			chi.URLParam(r, "subjectId"),
			input,
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "subject_not_found")
		case errors.Is(err, application.ErrInvalidTeacherSyllabus):
			logger.Warn("requête de syllabus invalide", "validation_error", err)
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		case err != nil:
			logger.Error(
				"enregistrement du syllabus impossible",
				"error_type", errorType(err),
				"error", err,
			)
			writeAccountError(w, stdhttp.StatusInternalServerError, "syllabus_save_failed")
		default:
			w.WriteHeader(stdhttp.StatusNoContent)
		}
	}, nil
}

func isJSONRequest(r *stdhttp.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}
