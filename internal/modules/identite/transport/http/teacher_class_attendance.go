package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	stdhttp "net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherClassAttendanceService interface {
	Read(
		context.Context,
		application.Principal,
		string,
		string,
	) ([]application.TeacherClassAttendanceRecord, error)
	Replace(
		context.Context,
		application.Principal,
		string,
		string,
		[]application.TeacherClassAttendanceRecord,
	) error
}

type teacherClassAttendanceRecordResponse struct {
	StudentID string `json:"student_id"`
	Status    string `json:"status"`
}

type teacherClassAttendanceResponse struct {
	Records []teacherClassAttendanceRecordResponse `json:"records"`
}

type teacherClassAttendanceRequest struct {
	Records []teacherClassAttendanceRecordResponse `json:"records"`
}

// NewTeacherClassAttendanceHandler lit ou remplace l'appel quotidien d'une classe.
func NewTeacherClassAttendanceHandler(
	service teacherClassAttendanceService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service des présences de classe est requis")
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
		date := chi.URLParam(r, "date")
		switch r.Method {
		case stdhttp.MethodGet:
			records, err := service.Read(r.Context(), principal, classID, date)
			if writeTeacherClassAttendanceError(w, logger, err) {
				return
			}
			response := teacherClassAttendanceResponse{
				Records: make([]teacherClassAttendanceRecordResponse, 0, len(records)),
			}
			for _, record := range records {
				response.Records = append(response.Records, teacherClassAttendanceRecordResponse{
					StudentID: record.StudentID,
					Status:    record.Status,
				})
			}
			writeTeacherJSON(w, stdhttp.StatusOK, response)
		case stdhttp.MethodPut:
			request := teacherClassAttendanceRequest{}
			decoder := json.NewDecoder(stdhttp.MaxBytesReader(w, r.Body, 1<<20))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&request); err != nil {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_attendance")
				return
			}
			if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_attendance")
				return
			}
			if request.Records == nil {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_attendance")
				return
			}
			records := make([]application.TeacherClassAttendanceRecord, 0, len(request.Records))
			for _, record := range request.Records {
				records = append(records, application.TeacherClassAttendanceRecord{
					StudentID: record.StudentID,
					Status:    record.Status,
				})
			}
			err := service.Replace(r.Context(), principal, classID, date, records)
			if writeTeacherClassAttendanceError(w, logger, err) {
				return
			}
			w.WriteHeader(stdhttp.StatusNoContent)
		default:
			w.WriteHeader(stdhttp.StatusMethodNotAllowed)
		}
	}, nil
}

func writeTeacherClassAttendanceError(
	w stdhttp.ResponseWriter,
	logger *slog.Logger,
	err error,
) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
	case errors.Is(err, application.ErrTeacherCourseNotFound),
		errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
		writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
	case errors.Is(err, application.ErrInvalidTeacherClassAttendance):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_attendance")
	case errors.Is(err, application.ErrTeacherClassAttendanceRosterChanged):
		writeAccountError(w, stdhttp.StatusConflict, "class_roster_changed")
	default:
		logger.Error("lecture ou enregistrement des présences indisponible",
			"error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, "attendance_unavailable")
	}
	return true
}
