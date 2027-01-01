package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	agendaClassID   = "aa111111-1111-4111-8111-111111111111"
	agendaSubjectID = "bb111111-1111-4111-8111-111111111111"
	agendaItemID    = "cc111111-1111-4111-8111-111111111111"
)

type studentAgendaReaderStub struct {
	agenda StudentAgenda
	userID domaine.UserID
	from   time.Time
	to     time.Time
	calls  int
	err    error
}

func (s *studentAgendaReaderStub) ReadStudentAgenda(
	_ context.Context,
	userID domaine.UserID,
	from, to time.Time,
) (StudentAgenda, error) {
	s.calls++
	s.userID = userID
	s.from = from
	s.to = to
	return s.agenda, s.err
}

func TestListStudentAgendaRequiresStudentAndValidRange(t *testing.T) {
	reader := &studentAgendaReaderStub{}
	service, err := NewListStudentAgenda(reader)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	to := from.Add(7 * 24 * time.Hour)

	if _, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		from,
		to,
	); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("Execute() = %v, attendu ErrStudentRoleRequired", err)
	}
	if _, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		to,
		from,
	); !errors.Is(err, ErrInvalidAgendaRange) {
		t.Fatalf("Execute() = %v, attendu ErrInvalidAgendaRange", err)
	}
	if reader.calls != 0 {
		t.Fatalf("une requête refusée ne doit pas lire le repository: %d appels", reader.calls)
	}

	agenda, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		from,
		to,
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if agenda.Events == nil || agenda.Homework == nil || reader.calls != 1 {
		t.Fatalf("résultat ou appels inattendus: %+v, appels=%d", agenda, reader.calls)
	}
}

type studentHomeworkStatusWriterStub struct {
	userID     domaine.UserID
	homeworkID string
	done       bool
	calls      int
}

func (s *studentHomeworkStatusWriterStub) SetStudentHomeworkDone(
	_ context.Context,
	userID domaine.UserID,
	homeworkID string,
	done bool,
) error {
	s.calls++
	s.userID = userID
	s.homeworkID = homeworkID
	s.done = done
	return nil
}

func TestSetStudentHomeworkStatusRequiresStudentAndValidID(t *testing.T) {
	writer := &studentHomeworkStatusWriterStub{}
	service, err := NewSetStudentHomeworkStatus(writer)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		agendaItemID,
		true,
	); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("Execute() = %v, attendu ErrStudentRoleRequired", err)
	}
	if err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		"invalid",
		true,
	); !errors.Is(err, ErrAgendaHomeworkNotFound) {
		t.Fatalf("Execute() = %v, attendu ErrAgendaHomeworkNotFound", err)
	}
	if writer.calls != 0 {
		t.Fatalf("les requêtes refusées ne doivent pas écrire: %d appels", writer.calls)
	}
	if err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		agendaItemID,
		true,
	); err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if writer.calls != 1 || writer.userID.String() != testUserID || !writer.done {
		t.Fatalf("mise à jour inattendue: %+v", writer)
	}
}

type teacherAgendaWriterStub struct {
	homework     TeacherHomeworkInput
	assessment   TeacherAssessmentInput
	announcement TeacherAnnouncementInput
	calls        int
	err          error
}

type teacherAnnouncementRealtimeStub struct {
	classID string
	calls   int
	err     error
}

func (s *teacherAnnouncementRealtimeStub) PublishClassAnnouncement(
	_ context.Context,
	classID string,
) error {
	s.calls++
	s.classID = classID
	return s.err
}

func (s *teacherAgendaWriterStub) CreateTeacherHomework(
	_ context.Context,
	_ domaine.UserID,
	input TeacherHomeworkInput,
) (string, error) {
	s.calls++
	s.homework = input
	return agendaItemID, s.err
}

func (s *teacherAgendaWriterStub) CreateTeacherAssessment(
	_ context.Context,
	_ domaine.UserID,
	input TeacherAssessmentInput,
) (string, error) {
	s.calls++
	s.assessment = input
	return agendaItemID, s.err
}

func (s *teacherAgendaWriterStub) CreateTeacherAnnouncement(
	_ context.Context,
	_ domaine.UserID,
	input TeacherAnnouncementInput,
) (string, error) {
	s.calls++
	s.announcement = input
	return agendaItemID, s.err
}

func TestCreateTeacherHomeworkValidatesAndNormalizesInput(t *testing.T) {
	writer := &teacherAgendaWriterStub{}
	service, err := NewCreateTeacherHomework(writer)
	if err != nil {
		t.Fatal(err)
	}
	dueAt := time.Date(2026, 11, 20, 16, 0, 0, 0, time.UTC)
	id, err := service.Execute(context.Background(), teacherPrincipal(), TeacherHomeworkInput{
		ClassID:      agendaClassID,
		SubjectID:    agendaSubjectID,
		Title:        "  Exercice 12  ",
		Instructions: "  Faire les questions 1 et 2. ",
		DueAt:        dueAt,
	})
	if err != nil || id != agendaItemID {
		t.Fatalf("Execute() = %q, %v", id, err)
	}
	if writer.calls != 1 ||
		writer.homework.Title != "Exercice 12" ||
		writer.homework.Instructions != "Faire les questions 1 et 2." {
		t.Fatalf("données non normalisées: %+v", writer.homework)
	}
	if _, err := service.Execute(context.Background(), teacherPrincipal(), TeacherHomeworkInput{
		ClassID:   agendaClassID,
		SubjectID: agendaSubjectID,
		Title:     "Devoir",
	}); !errors.Is(err, ErrInvalidTeacherAgendaItem) {
		t.Fatalf("devoir sans échéance: %v", err)
	}
	if writer.calls != 1 {
		t.Fatalf("un devoir invalide ne doit pas être écrit: %d appels", writer.calls)
	}
}

func TestCreateTeacherAssessmentAndAnnouncementValidate(t *testing.T) {
	writer := &teacherAgendaWriterStub{}
	assessmentService, err := NewCreateTeacherAssessment(writer)
	if err != nil {
		t.Fatal(err)
	}
	scheduledAt := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	id, err := assessmentService.Execute(
		context.Background(),
		teacherPrincipal(),
		TeacherAssessmentInput{
			ClassID:     agendaClassID,
			SubjectID:   agendaSubjectID,
			Title:       "Contrôle",
			ScheduledAt: scheduledAt,
			Topics:      []TeacherAgendaTopicInput{{Title: "Chapitre 3"}},
		},
	)
	if err != nil || id != agendaItemID || len(writer.assessment.Topics) != 1 {
		t.Fatalf("contrôle inattendu: id=%q err=%v input=%+v", id, err, writer.assessment)
	}

	broadcaster := &teacherAnnouncementRealtimeStub{}
	announcementService, err := NewCreateTeacherAnnouncement(writer, broadcaster)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := announcementService.Execute(
		context.Background(),
		teacherPrincipal(),
		TeacherAnnouncementInput{
			ClassID: agendaClassID,
			Kind:    "unknown",
			Title:   "Information",
			Body:    "Texte",
		},
	); !errors.Is(err, ErrInvalidTeacherAgendaItem) {
		t.Fatalf("type d'annonce invalide: %v", err)
	}
	if _, err := announcementService.Execute(
		context.Background(),
		teacherPrincipal(),
		TeacherAnnouncementInput{
			ClassID:              agendaClassID,
			SubjectID:            agendaSubjectID,
			Kind:                 "general",
			Title:                "Information",
			Body:                 "Texte",
			ToStudents:           true,
			DisplayDurationHours: 24,
		},
	); err != nil {
		t.Fatalf("annonce valide refusée: %v", err)
	}
	if writer.announcement.SubjectID != agendaSubjectID {
		t.Fatalf("la matière de l'annonce n'a pas été conservée: %+v", writer.announcement)
	}
	if broadcaster.calls != 1 || broadcaster.classID != agendaClassID {
		t.Fatalf("annonce non diffusée à la classe: %+v", broadcaster)
	}
	if _, err := announcementService.Execute(
		context.Background(),
		teacherPrincipal(),
		TeacherAnnouncementInput{
			ClassID:              agendaClassID,
			SubjectID:            agendaSubjectID,
			Kind:                 "late",
			Title:                "Je serai en retard",
			Body:                 "J'arrive dans 10 minutes.",
			ToParents:            true,
			DisplayDurationHours: 336,
		},
	); err != nil || !writer.announcement.ToParents ||
		writer.announcement.ToStudents ||
		writer.announcement.DisplayDurationHours != 336 {
		t.Fatalf("annonce parents/durée inattendue: err=%v input=%+v", err, writer.announcement)
	}
	if broadcaster.calls != 1 {
		t.Fatalf("une annonce destinée uniquement aux parents a été diffusée aux élèves: %+v", broadcaster)
	}
	for _, invalid := range []TeacherAnnouncementInput{
		{
			ClassID:              agendaClassID,
			SubjectID:            agendaSubjectID,
			Kind:                 "general",
			Title:                "Information",
			Body:                 "Texte",
			DisplayDurationHours: 24,
		},
		{
			ClassID:              agendaClassID,
			SubjectID:            agendaSubjectID,
			Kind:                 "general",
			Title:                "Information",
			Body:                 "Texte",
			ToStudents:           true,
			DisplayDurationHours: 72,
		},
		{
			ClassID:              agendaClassID,
			Kind:                 "general",
			Title:                "Information",
			Body:                 "Texte",
			ToStudents:           true,
			DisplayDurationHours: 24,
		},
	} {
		if _, err := announcementService.Execute(
			context.Background(),
			teacherPrincipal(),
			invalid,
		); !errors.Is(err, ErrInvalidTeacherAgendaItem) {
			t.Fatalf("annonce invalide acceptée: %+v err=%v", invalid, err)
		}
	}
	if writer.calls != 3 {
		t.Fatalf("nombre d'écritures inattendu: %d", writer.calls)
	}
}
