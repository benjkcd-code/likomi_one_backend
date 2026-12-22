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

type teacherClassDetailReader interface {
	Execute(context.Context, application.Principal, string) (application.TeacherClassDetail, error)
}

type classChapterResponse struct {
	ID                   string                       `json:"id"`
	Title                string                       `json:"title"`
	FirstPage            *int                         `json:"first_page"`
	LastPage             *int                         `json:"last_page"`
	Page                 string                       `json:"page"`
	Note                 string                       `json:"note"`
	Subtitles            []string                     `json:"subtitles"`
	CompletedSubtitles   []string                     `json:"completed_subtitles"`
	CompletedSubtitlesOn map[string]string            `json:"completed_subtitles_on"`
	Attachments          []classChapterAttachmentResp `json:"attachments"`
	Courses              []classChapterCourseResp     `json:"courses"`
	Weekday              *string                      `json:"weekday"`
	ScheduledOn          *string                      `json:"scheduled_on"`
}

type classChapterAttachmentResp struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

type classChapterCourseResp struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type classSlotResponse struct {
	Day  string `json:"day"`
	Time string `json:"time"`
	Room string `json:"room"`
}

type classSubjectDetailResponse struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Teacher     string                 `json:"teacher"`
	Note        string                 `json:"note"`
	AnnualHours *int                   `json:"annual_hours"`
	Chapters    []classChapterResponse `json:"chapters"`
	Slots       []classSlotResponse    `json:"slots"`
}

type classLessonDetailResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Room      string    `json:"room"`
	Chapter   string    `json:"chapter"`
	Published bool      `json:"published"`
}

type teacherClassDetailResponse struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Level        string  `json:"level"`
	SchoolName   string  `json:"school_name"`
	StudentCount int     `json:"student_count"`
	MaleCount    int     `json:"male_count"`
	FemaleCount  int     `json:"female_count"`
	AnnualHours  *int    `json:"annual_hours"`
	JoinCode     *string `json:"join_code"`
	Subject      string  `json:"subject"`
	Room         *string `json:"room"`
	Schedule     *string `json:"schedule"`
	Chapter      *string `json:"chapter"`
	NextLesson   *string `json:"next_lesson"`

	Subjects []classSubjectDetailResponse `json:"subjects"`
	Lessons  []classLessonDetailResponse  `json:"lessons"`
}

// NewTeacherClassDetailHandler renvoie le détail réel d'une classe du professeur.
func NewTeacherClassDetailHandler(
	service teacherClassDetailReader,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur du détail de classe est requis")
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
		detail, err := service.Execute(r.Context(), principal, chi.URLParam(r, "classId"))
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrTeacherCourseNotFound),
			errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
			// Une classe d'un autre professeur est indistinguable d'une classe
			// inexistante : la réponse ne révèle pas son existence.
			writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
			return
		case err != nil:
			logger.Error("lecture du détail de classe indisponible",
				"error_type", errorType(err),
				"error", err)
			writeAccountError(w, stdhttp.StatusInternalServerError, "class_unavailable")
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, teacherClassDetailResponseFrom(detail))
	}, nil
}

func teacherClassDetailResponseFrom(detail application.TeacherClassDetail) teacherClassDetailResponse {
	response := teacherClassDetailResponse{
		ID:           detail.ID,
		Name:         detail.Name,
		Level:        detail.Level,
		SchoolName:   detail.SchoolName,
		StudentCount: detail.StudentCount,
		MaleCount:    detail.MaleCount,
		FemaleCount:  detail.FemaleCount,
		AnnualHours:  detail.AnnualHours,
		JoinCode:     detail.JoinCode,
		Subject:      detail.Subject,
		Room:         detail.Room,
		Schedule:     detail.Schedule,
		Chapter:      detail.Chapter,
		NextLesson:   detail.NextLesson,
		Subjects:     make([]classSubjectDetailResponse, 0, len(detail.Subjects)),
		Lessons:      make([]classLessonDetailResponse, 0, len(detail.Lessons)),
	}
	for _, matiere := range detail.Subjects {
		subject := classSubjectDetailResponse{
			ID:          matiere.ID,
			Name:        matiere.Name,
			Teacher:     matiere.Teacher,
			Note:        matiere.Note,
			AnnualHours: matiere.AnnualHours,
			Chapters:    make([]classChapterResponse, 0, len(matiere.Chapters)),
			Slots:       make([]classSlotResponse, 0, len(matiere.Slots)),
		}
		for _, chapitre := range matiere.Chapters {
			chapter := classChapterResponse{
				ID:        chapitre.ID,
				Title:     chapitre.Title,
				FirstPage: chapitre.FirstPage,
				LastPage:  chapitre.LastPage,
				Page:      chapitre.Page,
				Note:      chapitre.Note,
				Subtitles: append([]string{}, chapitre.Subtitles...),
				CompletedSubtitles: append(
					[]string{},
					chapitre.CompletedSubtitles...,
				),
				CompletedSubtitlesOn: make(map[string]string, len(chapitre.CompletedSubtitlesOn)),
				Attachments:          make([]classChapterAttachmentResp, 0, len(chapitre.Attachments)),
				Courses:              make([]classChapterCourseResp, 0, len(chapitre.Courses)),
				Weekday:              chapterWeekday(chapitre.Weekday),
				ScheduledOn:          chapterScheduledOn(chapitre.ScheduledOn),
			}
			for subtitle, completedOn := range chapitre.CompletedSubtitlesOn {
				chapter.CompletedSubtitlesOn[subtitle] = completedOn.Format("2006-01-02")
			}
			for _, attachment := range chapitre.Attachments {
				chapter.Attachments = append(chapter.Attachments, classChapterAttachmentResp{
					ID:    attachment.ID,
					Title: attachment.Title,
					Kind:  attachment.Kind,
				})
			}
			for _, course := range chapitre.Courses {
				chapter.Courses = append(chapter.Courses, classChapterCourseResp{
					ID:    course.ID,
					Title: course.Title,
				})
			}
			subject.Chapters = append(subject.Chapters, chapter)
		}
		for _, creneau := range matiere.Slots {
			subject.Slots = append(subject.Slots, classSlotResponse{
				Day:  creneau.Day,
				Time: creneau.Time,
				Room: creneau.Room,
			})
		}
		response.Subjects = append(response.Subjects, subject)
	}
	for _, seance := range detail.Lessons {
		response.Lessons = append(response.Lessons, classLessonDetailResponse{
			ID:        seance.ID,
			Title:     seance.Title,
			StartsAt:  seance.StartsAt.UTC(),
			EndsAt:    seance.EndsAt.UTC(),
			Room:      seance.Room,
			Chapter:   seance.Chapter,
			Published: seance.Published,
		})
	}
	return response
}

func chapterWeekday(weekday *int16) *string {
	if weekday == nil {
		return nil
	}
	value := switchTeacherWeekday(*weekday)
	return &value
}

func chapterScheduledOn(scheduledOn *time.Time) *string {
	if scheduledOn == nil {
		return nil
	}
	value := scheduledOn.Format("2006-01-02")
	return &value
}

func switchTeacherWeekday(weekday int16) string {
	switch weekday {
	case 1:
		return "monday"
	case 2:
		return "tuesday"
	case 3:
		return "wednesday"
	case 4:
		return "thursday"
	case 5:
		return "friday"
	case 6:
		return "saturday"
	case 7:
		return "sunday"
	default:
		return ""
	}
}
