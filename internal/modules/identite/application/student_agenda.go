package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidAgendaRange       = errors.New("la période de l'agenda est invalide")
	ErrInvalidTeacherAgendaItem = errors.New("les informations de l'agenda sont invalides")
	ErrAgendaSubjectNotFound    = errors.New("la matière est introuvable")
	ErrAgendaClassNotAssigned   = errors.New("la classe n'est pas rattachée au professeur")
	ErrAgendaHomeworkNotFound   = errors.New("le devoir est introuvable")
)

const (
	maxAgendaRangeDays = 31
	maxAgendaTitle     = 200
	maxAgendaBody      = 4000
	maxAgendaMaterial  = 1000
	maxAgendaPlatform  = 80
	maxAgendaTopics    = 100
)

type StudentAgendaTopic struct {
	Title     string
	Detail    string
	ChapterID string
}

type StudentAgendaEvent struct {
	ID          string
	Type        string
	ClassID     string
	ClassIDs    []string
	Kind        string
	Subject     string
	TeacherName string
	Title       string
	Body        string
	Summary     string
	Material    string
	StartsAt    time.Time
	ExpiresAt   *time.Time
	CreatedAt   time.Time
	Urgent      bool
	Topics      []StudentAgendaTopic
}

type StudentAgendaHomework struct {
	ID           string
	ClassID      string
	Subject      string
	Title        string
	Instructions string
	AssignedAt   time.Time
	DueAt        time.Time
	ExerciseID   string
	LessonID     string
	Platform     string
	Done         bool
}

type StudentAgenda struct {
	Events   []StudentAgendaEvent
	Homework []StudentAgendaHomework
}

type StudentAgendaReader interface {
	ReadStudentAgenda(context.Context, domaine.UserID, time.Time, time.Time) (StudentAgenda, error)
}

type StudentHomeworkStatusWriter interface {
	SetStudentHomeworkDone(context.Context, domaine.UserID, string, bool) error
}

type SetStudentHomeworkStatus struct {
	writer StudentHomeworkStatusWriter
}

func NewSetStudentHomeworkStatus(writer StudentHomeworkStatusWriter) (*SetStudentHomeworkStatus, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur de l'état du devoir est requis")
	}
	return &SetStudentHomeworkStatus{writer: writer}, nil
}

func (uc *SetStudentHomeworkStatus) Execute(
	ctx context.Context,
	principal Principal,
	homeworkID string,
	done bool,
) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return ErrStudentRoleRequired
	}
	homeworkID = strings.TrimSpace(homeworkID)
	if !uuidPattern.MatchString(homeworkID) {
		return ErrAgendaHomeworkNotFound
	}
	return uc.writer.SetStudentHomeworkDone(ctx, principal.UserID(), homeworkID, done)
}

type ListStudentAgenda struct {
	reader StudentAgendaReader
}

func NewListStudentAgenda(reader StudentAgendaReader) (*ListStudentAgenda, error) {
	if reader == nil {
		return nil, errors.New("le lecteur de l'agenda élève est requis")
	}
	return &ListStudentAgenda{reader: reader}, nil
}

func (uc *ListStudentAgenda) Execute(
	ctx context.Context,
	principal Principal,
	from, to time.Time,
) (StudentAgenda, error) {
	if !principal.IsAuthenticated() {
		return StudentAgenda{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return StudentAgenda{}, ErrStudentRoleRequired
	}
	if !from.Before(to) || to.Sub(from) > maxAgendaRangeDays*24*time.Hour {
		return StudentAgenda{}, ErrInvalidAgendaRange
	}
	agenda, err := uc.reader.ReadStudentAgenda(ctx, principal.UserID(), from, to)
	if err != nil {
		return StudentAgenda{}, err
	}
	if agenda.Events == nil {
		agenda.Events = []StudentAgendaEvent{}
	}
	if agenda.Homework == nil {
		agenda.Homework = []StudentAgendaHomework{}
	}
	return agenda, nil
}

type TeacherAgendaTopicInput struct {
	Title     string
	Detail    string
	ChapterID string
}

type TeacherHomeworkInput struct {
	ClassID      string
	SubjectID    string
	ExerciseID   string
	LessonID     string
	Title        string
	Instructions string
	DueAt        time.Time
	Platform     string
}

type TeacherAssessmentInput struct {
	ClassID     string
	SubjectID   string
	Title       string
	Summary     string
	ScheduledAt time.Time
	Material    string
	Topics      []TeacherAgendaTopicInput
}

type TeacherAnnouncementInput struct {
	ClassID              string
	SubjectID            string
	Kind                 string
	Title                string
	Body                 string
	Urgent               bool
	UpdatesNotebook      bool
	StartsAt             *time.Time
	ToStudents           bool
	ToParents            bool
	DisplayDurationHours int
}

type TeacherAgendaWriter interface {
	CreateTeacherHomework(
		context.Context,
		domaine.UserID,
		TeacherHomeworkInput,
	) (string, error)
	CreateTeacherAssessment(
		context.Context,
		domaine.UserID,
		TeacherAssessmentInput,
	) (string, error)
	CreateTeacherAnnouncement(
		context.Context,
		domaine.UserID,
		TeacherAnnouncementInput,
	) (string, error)
}

type TeacherAnnouncementRealtimeBroadcaster interface {
	PublishClassAnnouncement(context.Context, string) error
}

type CreateTeacherHomework struct {
	writer TeacherAgendaWriter
}

func NewCreateTeacherHomework(writer TeacherAgendaWriter) (*CreateTeacherHomework, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur du devoir est requis")
	}
	return &CreateTeacherHomework{writer: writer}, nil
}

func (uc *CreateTeacherHomework) Execute(
	ctx context.Context,
	principal Principal,
	input TeacherHomeworkInput,
) (string, error) {
	if err := verifierProfesseur(principal); err != nil {
		return "", err
	}
	input.ClassID = strings.TrimSpace(input.ClassID)
	input.SubjectID = strings.TrimSpace(input.SubjectID)
	input.Title = strings.TrimSpace(input.Title)
	input.Instructions = strings.TrimSpace(input.Instructions)
	input.Platform = strings.TrimSpace(input.Platform)
	input.ExerciseID = strings.TrimSpace(input.ExerciseID)
	input.LessonID = strings.TrimSpace(input.LessonID)
	if !uuidPattern.MatchString(input.ClassID) ||
		!uuidPattern.MatchString(input.SubjectID) ||
		!longueurValide(input.Title, 1, maxAgendaTitle) ||
		utf8.RuneCountInString(input.Instructions) > maxAgendaBody ||
		utf8.RuneCountInString(input.Platform) > maxAgendaPlatform ||
		input.DueAt.IsZero() ||
		(input.ExerciseID != "" && !uuidPattern.MatchString(input.ExerciseID)) ||
		(input.LessonID != "" && !uuidPattern.MatchString(input.LessonID)) {
		return "", ErrInvalidTeacherAgendaItem
	}
	return uc.writer.CreateTeacherHomework(ctx, principal.UserID(), input)
}

type CreateTeacherAssessment struct {
	writer TeacherAgendaWriter
}

func NewCreateTeacherAssessment(writer TeacherAgendaWriter) (*CreateTeacherAssessment, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur du contrôle est requis")
	}
	return &CreateTeacherAssessment{writer: writer}, nil
}

func (uc *CreateTeacherAssessment) Execute(
	ctx context.Context,
	principal Principal,
	input TeacherAssessmentInput,
) (string, error) {
	if err := verifierProfesseur(principal); err != nil {
		return "", err
	}
	input.ClassID = strings.TrimSpace(input.ClassID)
	input.SubjectID = strings.TrimSpace(input.SubjectID)
	input.Title = strings.TrimSpace(input.Title)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Material = strings.TrimSpace(input.Material)
	if !uuidPattern.MatchString(input.ClassID) ||
		!uuidPattern.MatchString(input.SubjectID) ||
		!longueurValide(input.Title, 1, maxAgendaTitle) ||
		utf8.RuneCountInString(input.Summary) > maxAgendaBody ||
		utf8.RuneCountInString(input.Material) > maxAgendaMaterial ||
		input.ScheduledAt.IsZero() ||
		len(input.Topics) > maxAgendaTopics {
		return "", ErrInvalidTeacherAgendaItem
	}
	topics := make([]TeacherAgendaTopicInput, 0, len(input.Topics))
	for _, topic := range input.Topics {
		topic.Title = strings.TrimSpace(topic.Title)
		topic.Detail = strings.TrimSpace(topic.Detail)
		topic.ChapterID = strings.TrimSpace(topic.ChapterID)
		if !longueurValide(topic.Title, 1, maxAgendaTitle) ||
			utf8.RuneCountInString(topic.Detail) > maxAgendaBody ||
			(topic.ChapterID != "" && !uuidPattern.MatchString(topic.ChapterID)) {
			return "", ErrInvalidTeacherAgendaItem
		}
		topics = append(topics, topic)
	}
	input.Topics = topics
	return uc.writer.CreateTeacherAssessment(ctx, principal.UserID(), input)
}

type CreateTeacherAnnouncement struct {
	writer      TeacherAgendaWriter
	broadcaster TeacherAnnouncementRealtimeBroadcaster
}

func NewCreateTeacherAnnouncement(
	writer TeacherAgendaWriter,
	broadcasters ...TeacherAnnouncementRealtimeBroadcaster,
) (*CreateTeacherAnnouncement, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur de l'annonce est requis")
	}
	if len(broadcasters) > 1 {
		return nil, errors.New("un seul diffuseur Realtime peut être configuré")
	}
	var broadcaster TeacherAnnouncementRealtimeBroadcaster
	if len(broadcasters) == 1 {
		broadcaster = broadcasters[0]
	}
	return &CreateTeacherAnnouncement{writer: writer, broadcaster: broadcaster}, nil
}

func (uc *CreateTeacherAnnouncement) Execute(
	ctx context.Context,
	principal Principal,
	input TeacherAnnouncementInput,
) (string, error) {
	if err := verifierProfesseur(principal); err != nil {
		return "", err
	}
	input.ClassID = strings.TrimSpace(input.ClassID)
	input.Kind = strings.TrimSpace(input.Kind)
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	if !uuidPattern.MatchString(input.ClassID) ||
		!uuidPattern.MatchString(input.SubjectID) ||
		!validAnnouncementKind(input.Kind) ||
		!longueurValide(input.Title, 1, maxAgendaTitle) ||
		!longueurValide(input.Body, 1, maxAgendaBody) ||
		(!input.ToStudents && !input.ToParents) ||
		!validAnnouncementDuration(input.DisplayDurationHours) {
		return "", ErrInvalidTeacherAgendaItem
	}
	id, err := uc.writer.CreateTeacherAnnouncement(ctx, principal.UserID(), input)
	if err != nil {
		return "", err
	}
	if input.ToStudents && uc.broadcaster != nil {
		if err := uc.broadcaster.PublishClassAnnouncement(ctx, input.ClassID); err != nil {
			return "", fmt.Errorf("diffuser la publication Realtime: %w", err)
		}
	}
	return id, nil
}

func validAnnouncementDuration(hours int) bool {
	switch hours {
	case 24, 48, 168, 336:
		return true
	default:
		return false
	}
}

func validAnnouncementKind(kind string) bool {
	switch kind {
	case "room_change", "test", "administration", "meeting", "general", "late", "homework":
		return true
	default:
		return false
	}
}
