package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassDocumentSharingService interface {
	Read(
		context.Context,
		application.Principal,
		string,
	) (application.TeacherClassDocumentSharingSettings, error)
	Save(
		context.Context,
		application.Principal,
		string,
		application.TeacherClassDocumentSharingSettings,
	) error
}

type teacherClassDocumentSharingResponse struct {
	SubjectID        *string  `json:"subject_id"`
	Message          string   `json:"message"`
	TargetStudents   bool     `json:"target_students"`
	TargetStudentIDs []string `json:"target_student_ids"`
	TargetParents    bool     `json:"target_parents"`
	DurationHours    *int     `json:"duration_hours"`
}

type teacherClassDocumentSharingRequest struct {
	SubjectID        json.RawMessage `json:"subject_id"`
	Message          *string         `json:"message"`
	TargetStudents   *bool           `json:"target_students"`
	TargetStudentIDs *[]string       `json:"target_student_ids"`
	TargetParents    *bool           `json:"target_parents"`
	DurationHours    json.RawMessage `json:"duration_hours"`
}

func NewTeacherClassDocumentSharingSettingsHandler(
	service teacherClassDocumentSharingService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service des préférences de partage est requis")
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
		classID := chi.URLParam(r, "classId")
		switch r.Method {
		case stdhttp.MethodGet:
			settings, err := service.Read(r.Context(), principal, classID)
			if !teacherClassDocumentSharingReply(w, logger, err) {
				return
			}
			targetStudentIDs := settings.TargetStudentIDs
			if targetStudentIDs == nil {
				targetStudentIDs = []string{}
			}
			writeTeacherJSON(w, stdhttp.StatusOK, teacherClassDocumentSharingResponse{
				SubjectID:        settings.SubjectID,
				Message:          settings.Message,
				TargetStudents:   settings.TargetStudents,
				TargetStudentIDs: targetStudentIDs,
				TargetParents:    settings.TargetParents,
				DurationHours:    settings.DurationHours,
			})
		case stdhttp.MethodPut:
			if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
				writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
				return
			}
			var request teacherClassDocumentSharingRequest
			if !decodeTeacherCourseBody(w, r, &request) {
				return
			}
			if request.SubjectID == nil || request.TargetStudents == nil ||
				request.TargetParents == nil || request.DurationHours == nil {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
				return
			}
			var subjectID *string
			if !strings.EqualFold(strings.TrimSpace(string(request.SubjectID)), "null") {
				var value string
				if err := json.Unmarshal(request.SubjectID, &value); err != nil {
					writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
					return
				}
				subjectID = &value
			}
			message := ""
			if request.Message != nil {
				message = *request.Message
			}
			var targetStudentIDs []string
			if request.TargetStudentIDs != nil {
				targetStudentIDs = *request.TargetStudentIDs
			}
			var durationHours *int
			if !strings.EqualFold(strings.TrimSpace(string(request.DurationHours)), "null") {
				var value int
				if err := json.Unmarshal(request.DurationHours, &value); err != nil {
					writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
					return
				}
				durationHours = &value
			}
			err := service.Save(r.Context(), principal, classID, application.TeacherClassDocumentSharingSettings{
				SubjectID:        subjectID,
				Message:          message,
				TargetStudents:   *request.TargetStudents,
				TargetStudentIDs: targetStudentIDs,
				TargetParents:    *request.TargetParents,
				DurationHours:    durationHours,
			})
			if !teacherClassDocumentSharingReply(w, logger, err) {
				return
			}
			w.WriteHeader(stdhttp.StatusNoContent)
		default:
			w.WriteHeader(stdhttp.StatusMethodNotAllowed)
		}
	}, nil
}

func teacherClassDocumentSharingReply(
	w stdhttp.ResponseWriter,
	logger *slog.Logger,
	err error,
) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
	case errors.Is(err, application.ErrInvalidDocumentSharingSettings):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
	case errors.Is(err, application.ErrAgendaClassNotAssigned):
		writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
	default:
		logger.Error("préférences de partage des documents indisponibles", "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, "class_unavailable")
	}
	return false
}
