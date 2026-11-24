package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherDashboardReader interface {
	Execute(context.Context, application.Principal, time.Time) (application.TeacherDashboardData, error)
}

type teacherDashboardResponse struct {
	Date          string                                 `json:"date"`
	Classes       []teacherDashboardClassResponse        `json:"classes"`
	Lessons       []teacherDashboardLessonResponse       `json:"lessons"`
	SyllabusItems []teacherDashboardSyllabusItemResponse `json:"syllabus_items"`
}

type teacherDashboardClassResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Level        string `json:"level"`
	SchoolName   string `json:"school_name"`
	StudentCount int64  `json:"student_count"`
	MaleCount    int64  `json:"male_count"`
	FemaleCount  int64  `json:"female_count"`
}

type teacherDashboardLessonResponse struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Room        string    `json:"room"`
	ClassName   string    `json:"class_name"`
	SubjectName string    `json:"subject_name"`
	SchoolName  string    `json:"school_name"`
	Status      string    `json:"status"`
}

type teacherDashboardSyllabusItemResponse struct {
	ID                 string   `json:"id"`
	ChapterNumber      int32    `json:"chapter_number"`
	ChapterTitle       string   `json:"chapter_title"`
	Subtitles          []string `json:"subtitles"`
	CompletedSubtitles []string `json:"completed_subtitles"`
	ClassName          string   `json:"class_name"`
	SubjectName        string   `json:"subject_name"`
	SchoolName         string   `json:"school_name"`
	ScheduledOn        string   `json:"scheduled_on"`
	Overdue            bool     `json:"overdue"`
}

func NewTeacherDashboardHandler(service teacherDashboardReader, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service du tableau de bord professeur est requis")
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
		dayValue := r.URL.Query().Get("date")
		day, err := time.Parse("2006-01-02", dayValue)
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_date")
			return
		}
		data, err := service.Execute(r.Context(), principal, day)
		if errors.Is(err, application.ErrUnauthenticated) {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		if errors.Is(err, application.ErrTeacherRoleRequired) {
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		}
		if err != nil {
			logger.Error("lecture du tableau de bord professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "dashboard_unavailable")
			return
		}

		response := teacherDashboardResponse{
			Date:          day.Format("2006-01-02"),
			Classes:       make([]teacherDashboardClassResponse, 0, len(data.Classes)),
			Lessons:       make([]teacherDashboardLessonResponse, 0, len(data.Lessons)),
			SyllabusItems: make([]teacherDashboardSyllabusItemResponse, 0, len(data.SyllabusItems)),
		}
		for _, class := range data.Classes {
			response.Classes = append(response.Classes, teacherDashboardClassResponse{
				ID:           class.ID,
				Name:         class.Name,
				Level:        class.Level,
				SchoolName:   class.SchoolName,
				StudentCount: class.StudentCount,
				MaleCount:    class.MaleCount,
				FemaleCount:  class.FemaleCount,
			})
		}
		for _, lesson := range data.Lessons {
			response.Lessons = append(response.Lessons, teacherDashboardLessonResponse{
				ID:          lesson.ID,
				Title:       lesson.Title,
				StartsAt:    lesson.StartsAt,
				EndsAt:      lesson.EndsAt,
				Room:        lesson.Room,
				ClassName:   lesson.ClassName,
				SubjectName: lesson.SubjectName,
				SchoolName:  lesson.SchoolName,
				Status:      lesson.Status,
			})
		}
		for _, item := range data.SyllabusItems {
			response.SyllabusItems = append(response.SyllabusItems, teacherDashboardSyllabusItemResponse{
				ID:                 item.ID,
				ChapterNumber:      item.ChapterNumber,
				ChapterTitle:       item.ChapterTitle,
				Subtitles:          item.Subtitles,
				CompletedSubtitles: item.CompletedSubtitles,
				ClassName:          item.ClassName,
				SubjectName:        item.SubjectName,
				SchoolName:         item.SchoolName,
				ScheduledOn:        item.ScheduledOn.Format("2006-01-02"),
				Overdue:            item.Overdue,
			})
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(stdhttp.StatusOK)
		_ = json.NewEncoder(w).Encode(response)
	}, nil
}
