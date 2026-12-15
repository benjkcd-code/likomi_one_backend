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

type teacherClassSubjectNoteWriter interface {
	Execute(
		context.Context,
		application.Principal,
		string,
		string,
		string,
	) error
}

type teacherClassSubjectNoteRequest struct {
	Content *string `json:"content"`
}

func NewTeacherClassSubjectNoteHandler(
	service teacherClassSubjectNoteWriter,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur des notes de matière est requis")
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
		var input teacherClassSubjectNoteRequest
		if !decodeTeacherCourseBody(w, r, &input) {
			return
		}
		if input.Content == nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		err := service.Execute(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			chi.URLParam(r, "subjectId"),
			*input.Content,
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "subject_not_found")
		case errors.Is(err, application.ErrInvalidTeacherSubjectNote):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		case err != nil:
			logger.Error("enregistrement de la note partagée indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "class_unavailable")
		default:
			w.WriteHeader(stdhttp.StatusNoContent)
		}
	}, nil
}

type studentSharedClassSubjectNoteReader interface {
	Execute(
		context.Context,
		application.Principal,
	) ([]application.SharedClassSubjectNote, error)
}

type studentSharedClassSubjectNoteResponse struct {
	ClassSubjectID string    `json:"class_subject_id"`
	ClassID        string    `json:"class_id"`
	ClassName      string    `json:"class_name"`
	Subject        string    `json:"subject"`
	Teacher        string    `json:"teacher"`
	Content        string    `json:"content"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type studentSharedClassSubjectNotesResponse struct {
	Notes []studentSharedClassSubjectNoteResponse `json:"notes"`
}

func NewStudentSharedClassSubjectNotesHandler(
	service studentSharedClassSubjectNoteReader,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des notes partagées est requis")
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
		notes, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture des notes partagées indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "notes_unavailable")
			return
		}

		response := studentSharedClassSubjectNotesResponse{
			Notes: make([]studentSharedClassSubjectNoteResponse, 0, len(notes)),
		}
		for _, note := range notes {
			response.Notes = append(response.Notes, studentSharedClassSubjectNoteResponse{
				ClassSubjectID: note.ClassSubjectID,
				ClassID:        note.ClassID,
				ClassName:      note.ClassName,
				Subject:        note.Subject,
				Teacher:        note.Teacher,
				Content:        note.Content,
				UpdatedAt:      note.UpdatedAt.UTC(),
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}
