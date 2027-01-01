package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentAgendaLister interface {
	Execute(context.Context, application.Principal, time.Time, time.Time) (application.StudentAgenda, error)
}

type studentHomeworkStatusWriter interface {
	Execute(context.Context, application.Principal, string, bool) error
}

type studentAgendaTopicResponse struct {
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	ChapterID string `json:"chapter_id,omitempty"`
}

type studentAgendaEventResponse struct {
	ID        string                       `json:"id"`
	Type      string                       `json:"type"`
	ClassID   string                       `json:"class_id,omitempty"`
	ClassIDs  *[]string                    `json:"class_ids,omitempty"`
	Kind      string                       `json:"kind"`
	Subject   string                       `json:"subject"`
	Title     string                       `json:"title"`
	Body      string                       `json:"body"`
	Summary   string                       `json:"summary"`
	Material  string                       `json:"material"`
	StartsAt  string                       `json:"starts_at"`
	ExpiresAt *string                      `json:"expires_at,omitempty"`
	CreatedAt string                       `json:"created_at"`
	Urgent    bool                         `json:"urgent"`
	Topics    []studentAgendaTopicResponse `json:"topics"`
}

type studentAgendaHomeworkResponse struct {
	ID           string `json:"id"`
	ClassID      string `json:"class_id"`
	Subject      string `json:"subject"`
	Title        string `json:"title"`
	Instructions string `json:"instructions"`
	AssignedAt   string `json:"assigned_at"`
	DueAt        string `json:"due_at"`
	ExerciseID   string `json:"exercise_id,omitempty"`
	LessonID     string `json:"lesson_id,omitempty"`
	Platform     string `json:"platform,omitempty"`
	Done         bool   `json:"done"`
}

type studentAgendaResponse struct {
	Events   []studentAgendaEventResponse    `json:"events"`
	Homework []studentAgendaHomeworkResponse `json:"homework"`
}

type studentAgendaWeekLessonResponse struct {
	Time        string `json:"time"`
	Subject     string `json:"subject"`
	Room        string `json:"room"`
	RoomChanged bool   `json:"room_changed"`
}

type studentAgendaWeekHomeworkResponse struct {
	ID           string `json:"id"`
	ClassID      string `json:"class_id"`
	Subject      string `json:"subject"`
	Title        string `json:"title"`
	DueAt        string `json:"due_at"`
	GivenOn      string `json:"given_on"`
	Instructions string `json:"instructions"`
	Done         bool   `json:"done"`
	SessionID    string `json:"session_id,omitempty"`
	ExerciseID   string `json:"exercise_id,omitempty"`
	Platform     string `json:"platform,omitempty"`
}

type studentAgendaWeekTopicResponse struct {
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	ChapterID string `json:"chapter_id,omitempty"`
}

type studentAgendaWeekTestResponse struct {
	ID        string                           `json:"id"`
	ClassID   string                           `json:"class_id"`
	Subject   string                           `json:"subject"`
	Title     string                           `json:"title"`
	When      string                           `json:"when"`
	DaysLeft  int                              `json:"days_left"`
	Summary   string                           `json:"summary"`
	Topics    []studentAgendaWeekTopicResponse `json:"topics"`
	Material  string                           `json:"material"`
	Announced string                           `json:"announced"`
}

type studentAgendaWeekAnnouncementResponse struct {
	ID          string   `json:"id"`
	ClassIDs    []string `json:"class_ids"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Subject     string   `json:"subject"`
	TeacherName string   `json:"teacher_name"`
	StartsAt    string   `json:"starts_at"`
	PublishedAt string   `json:"published_at"`
	ExpiresAt   *string  `json:"expires_at"`
	Urgent      bool     `json:"urgent"`
}

type studentAgendaWeekResponse struct {
	Label         string                                  `json:"label"`
	Days          [][]studentAgendaWeekLessonResponse     `json:"days"`
	Homework      []studentAgendaWeekHomeworkResponse     `json:"homework"`
	Tests         []studentAgendaWeekTestResponse         `json:"tests"`
	Announcements []studentAgendaWeekAnnouncementResponse `json:"announcements"`
}

func NewStudentAgendaHandler(
	service studentAgendaLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	return NewStudentAgendaHandlerWithSchedule(service, nil, logger)
}

func NewStudentAgendaHandlerWithSchedule(
	service studentAgendaLister,
	schedule studentScheduleLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur de l'agenda élève est requis")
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
		weekKey := strings.TrimSpace(r.URL.Query().Get("week"))
		var from, to time.Time
		if weekKey != "" {
			var valid bool
			from, to, valid = studentAgendaWeekRange(weekKey)
			if !valid {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_week")
				return
			}
			if schedule == nil {
				logger.Error("lecture de l'emploi du temps pour l'agenda indisponible")
				writeAccountError(w, stdhttp.StatusInternalServerError, "agenda_unavailable")
				return
			}
		} else {
			var errFrom, errTo error
			from, errFrom = time.Parse(time.RFC3339, r.URL.Query().Get("from"))
			to, errTo = time.Parse(time.RFC3339, r.URL.Query().Get("to"))
			if errFrom != nil || errTo != nil {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_date_range")
				return
			}
		}
		agenda, err := service.Execute(r.Context(), principal, from, to)
		if writeStudentAgendaReadError(w, err, logger, "lecture de l'agenda élève indisponible") {
			return
		}

		if weekKey != "" {
			slots, err := schedule.Execute(r.Context(), principal)
			if writeStudentAgendaReadError(w, err, logger, "lecture de l'emploi du temps pour l'agenda indisponible") {
				return
			}
			writeTeacherJSON(w, stdhttp.StatusOK, studentAgendaWeek(from, agenda, slots))
			return
		}

		response := studentAgendaResponse{
			Events:   make([]studentAgendaEventResponse, 0, len(agenda.Events)),
			Homework: make([]studentAgendaHomeworkResponse, 0, len(agenda.Homework)),
		}
		for _, event := range agenda.Events {
			var expiresAt *string
			if event.ExpiresAt != nil {
				formatted := event.ExpiresAt.Format(time.RFC3339Nano)
				expiresAt = &formatted
			}
			item := studentAgendaEventResponse{
				ID:        event.ID,
				Type:      event.Type,
				ClassID:   event.ClassID,
				Kind:      event.Kind,
				Subject:   event.Subject,
				Title:     event.Title,
				Body:      event.Body,
				Summary:   event.Summary,
				Material:  event.Material,
				StartsAt:  event.StartsAt.Format(time.RFC3339Nano),
				ExpiresAt: expiresAt,
				CreatedAt: event.CreatedAt.Format(time.RFC3339Nano),
				Urgent:    event.Urgent,
				Topics:    make([]studentAgendaTopicResponse, 0, len(event.Topics)),
			}
			if event.Type == "announcement" {
				classIDs := event.ClassIDs
				if classIDs == nil {
					classIDs = []string{}
				}
				item.ClassIDs = &classIDs
			}
			for _, topic := range event.Topics {
				item.Topics = append(item.Topics, studentAgendaTopicResponse{
					Title:     topic.Title,
					Detail:    topic.Detail,
					ChapterID: topic.ChapterID,
				})
			}
			response.Events = append(response.Events, item)
		}
		for _, homework := range agenda.Homework {
			response.Homework = append(response.Homework, studentAgendaHomeworkResponse{
				ID:           homework.ID,
				ClassID:      homework.ClassID,
				Subject:      homework.Subject,
				Title:        homework.Title,
				Instructions: homework.Instructions,
				AssignedAt:   homework.AssignedAt.Format(time.RFC3339Nano),
				DueAt:        homework.DueAt.Format(time.RFC3339Nano),
				ExerciseID:   homework.ExerciseID,
				LessonID:     homework.LessonID,
				Platform:     homework.Platform,
				Done:         homework.Done,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

func writeStudentAgendaReadError(
	w stdhttp.ResponseWriter,
	err error,
	logger *slog.Logger,
	message string,
) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrStudentRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
	case errors.Is(err, application.ErrInvalidAgendaRange):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_date_range")
	default:
		logger.Error(message, "error_type", errorType(err), "error", err.Error())
		writeAccountError(w, stdhttp.StatusInternalServerError, "agenda_unavailable")
	}
	return true
}

func studentAgendaWeekRange(value string) (time.Time, time.Time, bool) {
	if len(value) != 8 || value[4:6] != "-W" ||
		strings.Trim(value[:4], "0123456789") != "" ||
		strings.Trim(value[6:], "0123456789") != "" {
		return time.Time{}, time.Time{}, false
	}
	year, err := strconv.Atoi(value[:4])
	if err != nil || year < 1 {
		return time.Time{}, time.Time{}, false
	}
	week, err := strconv.Atoi(value[6:])
	if err != nil || week < 1 || week > 53 {
		return time.Time{}, time.Time{}, false
	}
	location := time.FixedZone("Africa/Brazzaville", 3600)
	januaryFourth := time.Date(year, time.January, 4, 0, 0, 0, 0, location)
	daysBeforeMonday := (int(januaryFourth.Weekday()) + 6) % 7
	start := januaryFourth.AddDate(0, 0, -daysBeforeMonday+(week-1)*7)
	actualYear, actualWeek := start.ISOWeek()
	if actualYear != year || actualWeek != week {
		return time.Time{}, time.Time{}, false
	}
	return start, start.AddDate(0, 0, 7), true
}

func studentAgendaWeek(
	from time.Time,
	agenda application.StudentAgenda,
	slots []application.StudentScheduleSlot,
) studentAgendaWeekResponse {
	response := studentAgendaWeekResponse{
		Label:    studentAgendaWeekLabel(from),
		Days:     make([][]studentAgendaWeekLessonResponse, 7),
		Homework: make([]studentAgendaWeekHomeworkResponse, 0, len(agenda.Homework)),
		Tests:    make([]studentAgendaWeekTestResponse, 0, len(agenda.Events)),
		Announcements: make(
			[]studentAgendaWeekAnnouncementResponse,
			0,
			len(agenda.Events),
		),
	}
	for day := range response.Days {
		response.Days[day] = []studentAgendaWeekLessonResponse{}
	}
	for _, slot := range slots {
		day := int(slot.Weekday) - 1
		if day < 0 || day >= len(response.Days) ||
			strings.TrimSpace(slot.Time) == "" ||
			strings.TrimSpace(slot.Subject) == "" {
			continue
		}
		response.Days[day] = append(response.Days[day], studentAgendaWeekLessonResponse{
			Time:    slot.Time,
			Subject: slot.Subject,
			Room:    slot.Room,
		})
	}
	location := from.Location()
	for _, homework := range agenda.Homework {
		dueAt := homework.DueAt.In(location)
		assignedAt := homework.AssignedAt.In(location)
		response.Homework = append(response.Homework, studentAgendaWeekHomeworkResponse{
			ID:           homework.ID,
			ClassID:      homework.ClassID,
			Subject:      homework.Subject,
			Title:        homework.Title,
			DueAt:        dueAt.Format("2006-01-02"),
			GivenOn:      "Donné le " + studentAgendaDate(assignedAt),
			Instructions: homework.Instructions,
			Done:         homework.Done,
			SessionID:    homework.LessonID,
			ExerciseID:   homework.ExerciseID,
			Platform:     homework.Platform,
		})
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	for _, event := range agenda.Events {
		if event.Type == "announcement" {
			startsAt := event.StartsAt.In(location)
			classIDs := event.ClassIDs
			if classIDs == nil {
				classIDs = []string{}
			}
			var expiresAt *string
			if event.ExpiresAt != nil {
				formatted := event.ExpiresAt.In(location).Format(time.RFC3339Nano)
				expiresAt = &formatted
			}
			response.Announcements = append(
				response.Announcements,
				studentAgendaWeekAnnouncementResponse{
					ID:          event.ID,
					ClassIDs:    classIDs,
					Kind:        event.Kind,
					Title:       event.Title,
					Body:        event.Body,
					Subject:     event.Subject,
					TeacherName: event.TeacherName,
					StartsAt:    startsAt.Format(time.RFC3339Nano),
					PublishedAt: event.CreatedAt.In(location).Format(time.RFC3339Nano),
					ExpiresAt:   expiresAt,
					Urgent:      event.Urgent,
				},
			)
			continue
		}
		if event.Type != "assessment" {
			continue
		}
		scheduledAt := event.StartsAt.In(location)
		createdAt := event.CreatedAt.In(location)
		topics := make([]studentAgendaWeekTopicResponse, 0, len(event.Topics))
		for _, topic := range event.Topics {
			topics = append(topics, studentAgendaWeekTopicResponse{
				Title:     topic.Title,
				Detail:    topic.Detail,
				ChapterID: topic.ChapterID,
			})
		}
		eventDay := time.Date(scheduledAt.Year(), scheduledAt.Month(), scheduledAt.Day(), 0, 0, 0, 0, location)
		response.Tests = append(response.Tests, studentAgendaWeekTestResponse{
			ID:        event.ID,
			ClassID:   event.ClassID,
			Subject:   event.Subject,
			Title:     event.Title,
			When:      studentAgendaDate(scheduledAt) + " · " + studentAgendaTime(scheduledAt),
			DaysLeft:  int(eventDay.Sub(today) / (24 * time.Hour)),
			Summary:   event.Summary,
			Topics:    topics,
			Material:  event.Material,
			Announced: "Annoncé le " + studentAgendaDate(createdAt),
		})
	}
	return response
}

func studentAgendaWeekLabel(start time.Time) string {
	end := start.AddDate(0, 0, 6)
	if start.Month() == end.Month() {
		return fmt.Sprintf(
			"Semaine du %d au %d %s",
			start.Day(),
			end.Day(),
			studentAgendaMonth(start.Month()),
		)
	}
	return fmt.Sprintf(
		"Semaine du %d %s au %d %s",
		start.Day(),
		studentAgendaMonth(start.Month()),
		end.Day(),
		studentAgendaMonth(end.Month()),
	)
}

func studentAgendaDate(value time.Time) string {
	weekdays := [...]string{"Lun.", "Mar.", "Mer.", "Jeu.", "Ven.", "Sam.", "Dim."}
	weekday := (int(value.Weekday()) + 6) % len(weekdays)
	return fmt.Sprintf("%s %d %s", weekdays[weekday], value.Day(), studentAgendaMonth(value.Month()))
}

func studentAgendaMonth(month time.Month) string {
	months := [...]string{
		"janv.", "févr.", "mars", "avr.", "mai", "juin",
		"juil.", "août", "sept.", "oct.", "nov.", "déc.",
	}
	return months[int(month)-1]
}

func studentAgendaTime(value time.Time) string {
	if value.Minute() == 0 {
		return strconv.Itoa(value.Hour()) + "h"
	}
	return fmt.Sprintf("%dh%02d", value.Hour(), value.Minute())
}

func NewStudentHomeworkStatusHandler(
	service studentHomeworkStatusWriter,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur de l'état du devoir est requis")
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
		if !isJSONRequest(r) {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request struct {
			Done *bool `json:"done"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		if request.Done == nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		err := service.Execute(
			r.Context(),
			principal,
			chi.URLParam(r, "homeworkId"),
			*request.Done,
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
		case errors.Is(err, application.ErrAgendaHomeworkNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "homework_not_found")
		case err != nil:
			logger.Error("mise à jour de l'état du devoir impossible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "homework_status_failed")
		default:
			w.WriteHeader(stdhttp.StatusNoContent)
		}
	}, nil
}

type teacherHomeworkCreator interface {
	Execute(context.Context, application.Principal, application.TeacherHomeworkInput) (string, error)
}

type teacherHomeworkRequest struct {
	Title        string `json:"title"`
	Instructions string `json:"instructions"`
	DueAt        string `json:"due_at"`
	ExerciseID   string `json:"exercise_id"`
	LessonID     string `json:"lesson_id"`
	Platform     string `json:"platform"`
}

func NewTeacherHomeworkHandler(
	service teacherHomeworkCreator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur du devoir est requis")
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
		if !isJSONRequest(r) {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request teacherHomeworkRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		dueAt, err := time.Parse(time.RFC3339, request.DueAt)
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		id, err := service.Execute(r.Context(), principal, application.TeacherHomeworkInput{
			ClassID:      chi.URLParam(r, "classId"),
			SubjectID:    chi.URLParam(r, "subjectId"),
			Title:        request.Title,
			Instructions: request.Instructions,
			DueAt:        dueAt,
			ExerciseID:   request.ExerciseID,
			LessonID:     request.LessonID,
			Platform:     request.Platform,
		})
		if writeTeacherAgendaError(w, err, logger, "création du devoir", "homework") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, map[string]string{"id": id})
	}, nil
}

type teacherAssessmentTopicRequest struct {
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	ChapterID string `json:"chapter_id"`
}

type teacherAssessmentRequest struct {
	Title       string                          `json:"title"`
	Summary     string                          `json:"summary"`
	ScheduledAt string                          `json:"scheduled_at"`
	Material    string                          `json:"material"`
	Topics      []teacherAssessmentTopicRequest `json:"topics"`
}

type teacherAssessmentCreator interface {
	Execute(context.Context, application.Principal, application.TeacherAssessmentInput) (string, error)
}

func NewTeacherAssessmentHandler(
	service teacherAssessmentCreator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur du contrôle est requis")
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
		if !isJSONRequest(r) {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request teacherAssessmentRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		scheduledAt, err := time.Parse(time.RFC3339, request.ScheduledAt)
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		topics := make([]application.TeacherAgendaTopicInput, 0, len(request.Topics))
		for _, topic := range request.Topics {
			topics = append(topics, application.TeacherAgendaTopicInput{
				Title:     topic.Title,
				Detail:    topic.Detail,
				ChapterID: topic.ChapterID,
			})
		}
		id, err := service.Execute(r.Context(), principal, application.TeacherAssessmentInput{
			ClassID:     chi.URLParam(r, "classId"),
			SubjectID:   chi.URLParam(r, "subjectId"),
			Title:       request.Title,
			Summary:     request.Summary,
			ScheduledAt: scheduledAt,
			Material:    request.Material,
			Topics:      topics,
		})
		if writeTeacherAgendaError(w, err, logger, "création du contrôle", "assessment") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, map[string]string{"id": id})
	}, nil
}

type teacherAnnouncementRequest struct {
	SubjectID       string  `json:"subject_id"`
	Kind            string  `json:"kind"`
	Title           string  `json:"title"`
	Body            string  `json:"body"`
	Urgent          bool    `json:"urgent"`
	UpdatesNotebook bool    `json:"updates_notebook"`
	StartsAt        *string `json:"starts_at"`
	ToStudents      *bool   `json:"target_students"`
	ToParents       *bool   `json:"target_parents"`
	DurationHours   int     `json:"duration_hours"`
}

type teacherAnnouncementCreator interface {
	Execute(context.Context, application.Principal, application.TeacherAnnouncementInput) (string, error)
}

func NewTeacherAnnouncementHandler(
	service teacherAnnouncementCreator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("l'enregistreur de l'annonce est requis")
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
		if !isJSONRequest(r) {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request teacherAnnouncementRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		var startsAt *time.Time
		if request.StartsAt != nil {
			value, err := time.Parse(time.RFC3339, strings.TrimSpace(*request.StartsAt))
			if err != nil {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
				return
			}
			startsAt = &value
		}
		toStudents := request.ToStudents != nil && *request.ToStudents
		toParents := request.ToParents != nil && *request.ToParents
		if request.ToStudents == nil && request.ToParents == nil {
			toStudents = true
		}
		durationHours := request.DurationHours
		if durationHours == 0 {
			durationHours = 24
		}
		id, err := service.Execute(r.Context(), principal, application.TeacherAnnouncementInput{
			ClassID:              chi.URLParam(r, "classId"),
			SubjectID:            request.SubjectID,
			Kind:                 request.Kind,
			Title:                request.Title,
			Body:                 request.Body,
			Urgent:               request.Urgent,
			UpdatesNotebook:      request.UpdatesNotebook,
			StartsAt:             startsAt,
			ToStudents:           toStudents,
			ToParents:            toParents,
			DisplayDurationHours: durationHours,
		})
		if writeTeacherAgendaError(w, err, logger, "création de l'annonce", "announcement") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, map[string]string{"id": id})
	}, nil
}

func writeTeacherAgendaError(
	w stdhttp.ResponseWriter,
	err error,
	logger *slog.Logger,
	action, resource string,
) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
	case errors.Is(err, application.ErrInvalidTeacherAgendaItem):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
	case errors.Is(err, application.ErrAgendaSubjectNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "subject_not_found")
	case errors.Is(err, application.ErrAgendaClassNotAssigned):
		writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
	default:
		logger.Error(action+" indisponible", "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, resource+"_save_failed")
	}
	return true
}
