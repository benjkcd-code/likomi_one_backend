package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentFreeNotesService interface {
	List(context.Context, application.Principal) ([]application.StudentFreeNote, error)
	Create(context.Context, application.Principal, application.StudentFreeNoteInput) (application.StudentFreeNote, error)
	Update(context.Context, application.Principal, string, application.StudentFreeNoteInput) (application.StudentFreeNote, error)
	Delete(context.Context, application.Principal, string) error
}

type studentFreeNoteRequest struct {
	Content        string                                 `json:"content"`
	ClassSubjectID string                                 `json:"class_subject_id"`
	ChapterID      string                                 `json:"chapter_id"`
	LessonID       string                                 `json:"lesson_id"`
	BoldRanges     []application.StudentFreeNoteBoldRange `json:"bold_ranges"`
}

type studentFreeNoteResponse struct {
	ID             string                                 `json:"id"`
	Content        string                                 `json:"content"`
	ClassSubjectID string                                 `json:"class_subject_id,omitempty"`
	Subject        string                                 `json:"subject,omitempty"`
	ChapterID      string                                 `json:"chapter_id,omitempty"`
	ChapterTitle   string                                 `json:"chapter_title,omitempty"`
	LessonID       string                                 `json:"lesson_id,omitempty"`
	LessonTitle    string                                 `json:"lesson_title,omitempty"`
	BoldRanges     []application.StudentFreeNoteBoldRange `json:"bold_ranges"`
	CreatedAt      string                                 `json:"created_at"`
	UpdatedAt      string                                 `json:"updated_at"`
}

type studentFreeNotesResponse struct {
	Notes []studentFreeNoteResponse `json:"notes"`
}

func NewStudentFreeNotesHandler(
	service studentFreeNotesService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, stdhttp.HandlerFunc, stdhttp.HandlerFunc, stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, nil, nil, nil, errors.New("le service des notes libres est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	list := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		notes, err := service.List(r.Context(), principal)
		if writeStudentFreeNoteError(w, err, logger, "lecture des notes libres") {
			return
		}
		response := studentFreeNotesResponse{Notes: make([]studentFreeNoteResponse, 0, len(notes))}
		for _, note := range notes {
			response.Notes = append(response.Notes, studentFreeNoteResponseFrom(note))
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}

	create := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		input, ok := decodeStudentFreeNoteRequest(w, r)
		if !ok {
			return
		}
		note, err := service.Create(r.Context(), principal, input)
		if writeStudentFreeNoteError(w, err, logger, "création d'une note libre") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, studentFreeNoteResponseFrom(note))
	}

	update := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		input, ok := decodeStudentFreeNoteRequest(w, r)
		if !ok {
			return
		}
		note, err := service.Update(r.Context(), principal, chi.URLParam(r, "noteId"), input)
		if writeStudentFreeNoteError(w, err, logger, "mise à jour d'une note libre") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, studentFreeNoteResponseFrom(note))
	}

	remove := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		err := service.Delete(r.Context(), principal, chi.URLParam(r, "noteId"))
		if writeStudentFreeNoteError(w, err, logger, "suppression d'une note libre") {
			return
		}
		w.WriteHeader(stdhttp.StatusNoContent)
	}
	return list, create, update, remove, nil
}

func decodeStudentFreeNoteRequest(
	w stdhttp.ResponseWriter,
	r *stdhttp.Request,
) (application.StudentFreeNoteInput, bool) {
	if !isJSONRequest(r) {
		writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
		return application.StudentFreeNoteInput{}, false
	}
	var request studentFreeNoteRequest
	if !decodeTeacherCourseBody(w, r, &request) {
		return application.StudentFreeNoteInput{}, false
	}
	return application.StudentFreeNoteInput{
		Content:        request.Content,
		ClassSubjectID: request.ClassSubjectID,
		ChapterID:      request.ChapterID,
		LessonID:       request.LessonID,
		BoldRanges:     request.BoldRanges,
	}, true
}

func studentFreeNoteResponseFrom(note application.StudentFreeNote) studentFreeNoteResponse {
	boldRanges := note.BoldRanges
	if boldRanges == nil {
		boldRanges = []application.StudentFreeNoteBoldRange{}
	}
	return studentFreeNoteResponse{
		ID:             note.ID,
		Content:        note.Content,
		ClassSubjectID: note.ClassSubjectID,
		Subject:        note.Subject,
		ChapterID:      note.ChapterID,
		ChapterTitle:   note.ChapterTitle,
		LessonID:       note.LessonID,
		LessonTitle:    note.LessonTitle,
		BoldRanges:     boldRanges,
		CreatedAt:      note.CreatedAt.Format(time.RFC3339Nano),
		UpdatedAt:      note.UpdatedAt.Format(time.RFC3339Nano),
	}
}

func writeStudentFreeNoteError(
	w stdhttp.ResponseWriter,
	err error,
	logger *slog.Logger,
	action string,
) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrStudentRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
	case errors.Is(err, application.ErrInvalidStudentFreeNote):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
	case errors.Is(err, application.ErrStudentFreeNoteNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "note_not_found")
	case errors.Is(err, application.ErrStudentFreeNoteAssociationUnavailable):
		writeAccountError(w, stdhttp.StatusNotFound, "course_not_available")
	default:
		logger.Error(action+" indisponible", "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, "free_note_failed")
	}
	return true
}
