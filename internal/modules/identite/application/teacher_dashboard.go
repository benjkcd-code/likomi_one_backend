package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var ErrTeacherRoleRequired = errors.New("le rôle professeur est requis")

type TeacherDashboardClass struct {
	ID           string
	Name         string
	Level        string
	SchoolName   string
	StudentCount int64
	MaleCount    int64
	FemaleCount  int64
}

type TeacherDashboardLesson struct {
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

type TeacherDashboardSyllabusItem struct {
	ID                 string
	ChapterNumber      int32
	ChapterTitle       string
	Subtitles          []string
	CompletedSubtitles []string
	ClassName          string
	SubjectName        string
	SchoolName         string
	ScheduledOn        time.Time
	Overdue            bool
}

type TeacherDashboardData struct {
	Classes       []TeacherDashboardClass
	Lessons       []TeacherDashboardLesson
	SyllabusItems []TeacherDashboardSyllabusItem
}

type TeacherDashboardReader interface {
	ReadTeacherDashboard(context.Context, domaine.UserID, time.Time) (TeacherDashboardData, error)
}

type GetTeacherDashboard struct {
	reader TeacherDashboardReader
}

func NewGetTeacherDashboard(reader TeacherDashboardReader) (*GetTeacherDashboard, error) {
	if reader == nil {
		return nil, fmt.Errorf("le lecteur du tableau de bord professeur est requis")
	}
	return &GetTeacherDashboard{reader: reader}, nil
}

func (uc *GetTeacherDashboard) Execute(
	ctx context.Context,
	principal Principal,
	day time.Time,
) (TeacherDashboardData, error) {
	if !principal.IsAuthenticated() {
		return TeacherDashboardData{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return TeacherDashboardData{}, ErrTeacherRoleRequired
	}
	data, err := uc.reader.ReadTeacherDashboard(ctx, principal.UserID(), day)
	if err != nil {
		return TeacherDashboardData{}, fmt.Errorf("lire le tableau de bord professeur: %w", err)
	}
	if data.Classes == nil {
		data.Classes = []TeacherDashboardClass{}
	}
	if data.Lessons == nil {
		data.Lessons = []TeacherDashboardLesson{}
	}
	if data.SyllabusItems == nil {
		data.SyllabusItems = []TeacherDashboardSyllabusItem{}
	}
	return data, nil
}
