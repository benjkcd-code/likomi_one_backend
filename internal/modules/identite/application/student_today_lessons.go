package application

import (
	"context"
	"errors"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type StudentTodayLesson struct {
	ID          string
	Title       string
	StartsAt    time.Time
	EndsAt      time.Time
	Room        string
	ClassName   string
	SubjectName string
	SchoolName  string
	Status      string
}

type StudentTodaySyllabusItem struct {
	ID                   string
	ChapterNumber        int32
	ChapterTitle         string
	Subtitles            []string
	CompletedSubtitles   []string
	CompletedSubtitlesOn map[string]time.Time
	ClassName            string
	SubjectName          string
	SchoolName           string
	ScheduledOn          time.Time
	Overdue              bool
}

type StudentTodayLessonsData struct {
	Lessons       []StudentTodayLesson
	SyllabusItems []StudentTodaySyllabusItem
}

type StudentTodayLessonsReader interface {
	ReadStudentTodayLessons(
		context.Context,
		domaine.UserID,
		time.Time,
	) (StudentTodayLessonsData, error)
}

type ListStudentTodayLessons struct {
	reader StudentTodayLessonsReader
}

func NewListStudentTodayLessons(reader StudentTodayLessonsReader) (*ListStudentTodayLessons, error) {
	if reader == nil {
		return nil, errors.New("le lecteur des cours du jour de l'élève est requis")
	}
	return &ListStudentTodayLessons{reader: reader}, nil
}

func (uc *ListStudentTodayLessons) Execute(
	ctx context.Context,
	principal Principal,
	day time.Time,
) (StudentTodayLessonsData, error) {
	if !principal.IsAuthenticated() {
		return StudentTodayLessonsData{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return StudentTodayLessonsData{}, ErrStudentRoleRequired
	}
	data, err := uc.reader.ReadStudentTodayLessons(ctx, principal.UserID(), day)
	if err != nil {
		return StudentTodayLessonsData{}, err
	}
	if data.Lessons == nil {
		data.Lessons = []StudentTodayLesson{}
	}
	if data.SyllabusItems == nil {
		data.SyllabusItems = []StudentTodaySyllabusItem{}
	}
	return data, nil
}
