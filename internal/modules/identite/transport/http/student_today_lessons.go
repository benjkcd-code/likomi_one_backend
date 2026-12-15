package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentTodayLessonsLister interface {
	Execute(
		context.Context,
		application.Principal,
		time.Time,
	) (application.StudentTodayLessonsData, error)
}

type studentTodayLessonResponse struct {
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

type studentTodayLessonsResponse struct {
	Date          string                             `json:"date"`
	Lessons       []studentTodayLessonResponse       `json:"lessons"`
	SyllabusItems []studentTodaySyllabusItemResponse `json:"syllabus_items"`
}

type studentTodaySyllabusItemResponse struct {
	ID                   string            `json:"id"`
	ChapterNumber        int32             `json:"chapter_number"`
	ChapterTitle         string            `json:"chapter_title"`
	Subtitles            []string          `json:"subtitles"`
	CompletedSubtitles   []string          `json:"completed_subtitles"`
	CompletedSubtitlesOn map[string]string `json:"completed_subtitles_on"`
	ClassName            string            `json:"class_name"`
	SubjectName          string            `json:"subject_name"`
	SchoolName           string            `json:"school_name"`
	ScheduledOn          string            `json:"scheduled_on"`
	Overdue              bool              `json:"overdue"`
}

func NewStudentTodayLessonsHandler(
	service studentTodayLessonsLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service des cours du jour élève est requis")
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

		loc := time.FixedZone("Africa/Brazzaville", 3600)
		now := time.Now().In(loc)
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		if dateValue := r.URL.Query().Get("date"); dateValue != "" {
			parsed, err := time.ParseInLocation("2006-01-02", dateValue, loc)
			if err != nil {
				writeAccountError(w, stdhttp.StatusBadRequest, "invalid_date")
				return
			}
			day = parsed
		}

		data, err := service.Execute(r.Context(), principal, day)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture des cours du jour élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "lessons_unavailable")
			return
		}

		response := studentTodayLessonsResponse{
			Date:          day.Format("2006-01-02"),
			Lessons:       make([]studentTodayLessonResponse, 0, len(data.Lessons)),
			SyllabusItems: make([]studentTodaySyllabusItemResponse, 0, len(data.SyllabusItems)),
		}
		for _, lesson := range data.Lessons {
			response.Lessons = append(response.Lessons, studentTodayLessonResponse{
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
			completedSubtitlesOn := make(map[string]string, len(item.CompletedSubtitlesOn))
			for subtitle, date := range item.CompletedSubtitlesOn {
				completedSubtitlesOn[subtitle] = date.Format("2006-01-02")
			}
			response.SyllabusItems = append(response.SyllabusItems, studentTodaySyllabusItemResponse{
				ID:                   item.ID,
				ChapterNumber:        item.ChapterNumber,
				ChapterTitle:         item.ChapterTitle,
				Subtitles:            item.Subtitles,
				CompletedSubtitles:   item.CompletedSubtitles,
				CompletedSubtitlesOn: completedSubtitlesOn,
				ClassName:            item.ClassName,
				SubjectName:          item.SubjectName,
				SchoolName:           item.SchoolName,
				ScheduledOn:          item.ScheduledOn.Format("2006-01-02"),
				Overdue:              item.Overdue,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}
