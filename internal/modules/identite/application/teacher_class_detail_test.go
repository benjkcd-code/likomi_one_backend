package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	detailClassID   = "aa111111-1111-4111-8111-111111111111"
	detailSubjectID = "bb111111-1111-4111-8111-111111111111"
	detailAutreID   = "cc111111-1111-4111-8111-111111111111"
)

type classDetailReaderStub struct {
	record      ClassDetailRecord
	err         error
	classID     string
	appels      int
	teacherID   domaine.UserID
	regenerated string
}

func (s *classDetailReaderStub) ReadTeacherClassDetail(
	_ context.Context,
	teacherID domaine.UserID,
	classID string,
) (ClassDetailRecord, error) {
	s.appels++
	s.teacherID = teacherID
	s.classID = classID
	return s.record, s.err
}

func seanceBrazzaville(jour time.Time, heure, minute int, duree time.Duration, salle, chapitre string) LessonRecord {
	lieu, err := time.LoadLocation("Africa/Brazzaville")
	if err != nil {
		paniqueTest(err)
	}
	debut := time.Date(jour.Year(), jour.Month(), jour.Day(), heure, minute, 0, 0, lieu)
	return LessonRecord{
		ClassSubjectID: detailSubjectID,
		Title:          "Séance",
		StartsAt:       debut,
		EndsAt:         debut.Add(duree),
		Room:           salle,
		ChapterTitle:   chapitre,
		Status:         "planned",
	}
}

func paniqueTest(err error) { panic(err) }

func TestGetTeacherClassDetailSansSeanceRenvoieDesChampsAbsents(t *testing.T) {
	reader := &classDetailReaderStub{record: ClassDetailRecord{
		ID:           detailClassID,
		Name:         "3e B",
		Level:        "3e",
		SchoolName:   "Collège Bo-yekoli",
		StudentCount: 0,
		Subjects: []SubjectRecord{
			{ID: detailSubjectID, Name: "Mathématiques", TeacherName: "Ada Lovelace"},
		},
		Chapters: []ChapterRecord{},
		Lessons:  []LessonRecord{},
	}}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}

	if detail.JoinCode != nil {
		t.Fatal("le code de classe ne peut pas être restitué : seule son empreinte est stockée")
	}
	if detail.Room != nil || detail.Schedule != nil || detail.Chapter != nil || detail.NextLesson != nil {
		t.Fatalf("aucune séance ne doit produire de valeur: %+v", detail)
	}
	if detail.Subject != "Mathématiques" {
		t.Fatalf("matière principale inattendue: %q", detail.Subject)
	}
	if len(detail.Subjects) != 1 || detail.Subjects[0].Teacher != "Ada Lovelace" {
		t.Fatalf("matières inattendues: %+v", detail.Subjects)
	}
	if detail.Subjects[0].Chapters == nil || len(detail.Subjects[0].Chapters) != 0 {
		t.Fatal("les chapitres doivent être une liste vide, jamais nulle")
	}
	if detail.Lessons == nil {
		t.Fatal("les séances doivent être une liste vide, jamais nulle")
	}
}

func TestGetTeacherClassDetailDeriveLesChampsDeLaProchaineSeance(t *testing.T) {
	jour := time.Now()
	reader := &classDetailReaderStub{record: ClassDetailRecord{
		ID:    detailClassID,
		Name:  "3e B",
		Level: "3e",
		Subjects: []SubjectRecord{
			{ID: detailSubjectID, Name: "Mathématiques", TeacherName: "Ada Lovelace"},
		},
		Chapters: []ChapterRecord{
			{ID: "ch1", ClassSubjectID: detailSubjectID, Title: "Fonctions affines"},
		},
		ChapterAttachments: []ChapterAttachmentRecord{{
			ChapterID:  "ch1",
			DocumentID: "document-id",
			Title:      "Fiche",
			Kind:       "exercice",
		}},
		Lessons: []LessonRecord{
			seanceBrazzaville(jour, 8, 0, 2*time.Hour, "B12", "Fonctions affines"),
			seanceBrazzaville(jour.AddDate(0, 0, 2), 8, 0, 2*time.Hour, "B12", "Fonctions affines"),
		},
	}}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}

	if detail.Room == nil || *detail.Room != "B12" {
		t.Fatalf("salle inattendue: %+v", detail.Room)
	}
	if detail.Schedule == nil || *detail.Schedule == "" {
		t.Fatalf("horaire inattendu: %+v", detail.Schedule)
	}
	if detail.Chapter == nil || *detail.Chapter != "Fonctions affines" {
		t.Fatalf("chapitre inattendu: %+v", detail.Chapter)
	}
	if detail.NextLesson == nil || *detail.NextLesson == "" {
		t.Fatalf("prochain cours inattendu: %+v", detail.NextLesson)
	}
	if len(detail.Lessons) != 2 {
		t.Fatalf("séances inattendues: %d", len(detail.Lessons))
	}
	if len(detail.Subjects[0].Chapters[0].Attachments) != 1 ||
		detail.Subjects[0].Chapters[0].Attachments[0].ID != "document-id" ||
		detail.Subjects[0].Chapters[0].Attachments[0].Kind != "exercice" {
		t.Fatalf("ressources du chapitre inattendues: %+v", detail.Subjects[0].Chapters[0].Attachments)
	}
}

func TestGetTeacherClassDetailDedupliqueLesCreneaux(t *testing.T) {
	jour := time.Now()
	reader := &classDetailReaderStub{record: ClassDetailRecord{
		ID: detailClassID,
		Subjects: []SubjectRecord{
			{ID: detailSubjectID, Name: "Mathématiques"},
		},
		Lessons: []LessonRecord{
			seanceBrazzaville(jour, 8, 0, 2*time.Hour, "B12", ""),
			seanceBrazzaville(jour.AddDate(0, 0, 7), 8, 0, 2*time.Hour, "B12", ""),
			seanceBrazzaville(jour.AddDate(0, 0, 1), 10, 30, time.Hour, "", ""),
		},
	}}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}

	creneaux := detail.Subjects[0].Slots
	if len(creneaux) != 2 {
		t.Fatalf("créneaux attendus: 2, reçus: %+v", creneaux)
	}
	if creneaux[0].Time != "8h – 10h" || creneaux[0].Room != "B12" {
		t.Fatalf("créneau inattendu: %+v", creneaux[0])
	}
	if creneaux[1].Time != "10h30 – 11h30" || creneaux[1].Room != "" {
		t.Fatalf("créneau inattendu: %+v", creneaux[1])
	}
}

func TestGetTeacherClassDetailPrefereLesCreneauxHebdomadairesEnregistres(t *testing.T) {
	record := ClassDetailRecord{
		ID:   detailClassID,
		Name: "3e B",
		Subjects: []SubjectRecord{{
			ID:                 detailSubjectID,
			Name:               "Mathématiques",
			ScheduleConfigured: true,
		}},
		ScheduleSlots: []ScheduleSlotRecord{
			{
				ClassSubjectID: detailSubjectID,
				Weekday:        1,
				Time:           "8h – 10h",
				Room:           "B12",
			},
			{ClassSubjectID: detailSubjectID, Weekday: 6, Time: "9h – 10h"},
			{ClassSubjectID: detailSubjectID, Weekday: 7, Time: "10h – 11h"},
		},
		Lessons: []LessonRecord{
			seanceBrazzaville(time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), 8, 0, 2*time.Hour, "C04", "Ancien créneau"),
		},
	}
	service, err := NewGetTeacherClassDetail(&classDetailReaderStub{record: record})
	if err != nil {
		t.Fatal(err)
	}

	detail, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	slots := detail.Subjects[0].Slots
	if len(slots) != 3 ||
		slots[0].Day != "lun." ||
		slots[0].Time != "8h – 10h" ||
		slots[0].Room != "B12" ||
		slots[1].Day != "sam." ||
		slots[2].Day != "dim." {
		t.Fatalf("créneau récurrent inattendu: %+v", slots)
	}
}

func TestGetTeacherClassDetailRespecteUnEmploiDuTempsVideEnregistre(t *testing.T) {
	record := ClassDetailRecord{
		ID:   detailClassID,
		Name: "3e B",
		Subjects: []SubjectRecord{{
			ID:                 detailSubjectID,
			Name:               "Mathématiques",
			ScheduleConfigured: true,
		}},
		Lessons: []LessonRecord{
			seanceBrazzaville(time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), 8, 0, 2*time.Hour, "B12", "Ancienne séance"),
		},
	}
	service, err := NewGetTeacherClassDetail(&classDetailReaderStub{record: record})
	if err != nil {
		t.Fatal(err)
	}

	detail, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if len(detail.Subjects[0].Slots) != 0 {
		t.Fatalf("un emploi du temps explicitement vide a été remplacé: %+v", detail.Subjects[0].Slots)
	}
}

func TestGetTeacherClassDetailIgnoreLesSeancesPassees(t *testing.T) {
	passe := time.Now().AddDate(0, 0, -3)
	reader := &classDetailReaderStub{record: ClassDetailRecord{
		ID:       detailClassID,
		Subjects: []SubjectRecord{{ID: detailSubjectID, Name: "Mathématiques"}},
		Lessons:  []LessonRecord{seanceBrazzaville(passe, 8, 0, 2*time.Hour, "B12", "Ancien chapitre")},
	}}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if detail.NextLesson != nil || detail.Room != nil || detail.Chapter != nil {
		t.Fatalf("une séance passée ne doit rien alimenter: %+v", detail)
	}
	if len(detail.Subjects[0].Slots) != 1 {
		t.Fatal("les créneaux passés restent visibles dans l'emploi du temps de la matière")
	}
}

func TestGetTeacherClassDetailRefuseUneClasseDUnAutreProfesseur(t *testing.T) {
	reader := &classDetailReaderStub{err: ErrTeacherCourseNotFound}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(context.Background(), teacherPrincipal(), detailAutreID)
	if !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("erreur = %v, attendue classe introuvable", err)
	}
}

func TestGetTeacherClassDetailExigeLeRoleProfesseur(t *testing.T) {
	reader := &classDetailReaderStub{}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		detailClassID,
	)
	if !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("erreur = %v, attendu rôle professeur", err)
	}
	if reader.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func TestGetTeacherClassDetailRefuseUnIdentifiantInvalide(t *testing.T) {
	reader := &classDetailReaderStub{}
	service, err := NewGetTeacherClassDetail(reader)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(context.Background(), teacherPrincipal(), "pas-un-uuid"); !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("erreur = %v, attendue classe introuvable", err)
	}
	if reader.appels != 0 {
		t.Fatal("le repository ne devait pas être appelé")
	}
}

func (s *classDetailReaderStub) RegenerateClassJoinCode(
	_ context.Context,
	_ domaine.UserID,
	classID, joinCode, _ string,
	expiresAt time.Time,
) (string, time.Time, error) {
	s.regenerated = joinCode
	return joinCode, expiresAt, s.err
}

var _ TeacherClassDetailReader = (*classDetailReaderStub)(nil)

func TestRegenerateClassJoinCodeRenvoieLeNouveauCode(t *testing.T) {
	reader := &classDetailReaderStub{}
	service, err := NewRegenerateClassJoinCode(reader)
	if err != nil {
		t.Fatal(err)
	}
	service.clock = func() time.Time {
		return time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	}

	resultat, err := service.Execute(context.Background(), teacherPrincipal(), detailClassID)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if resultat.JoinCode == "" || !strings.Contains(resultat.JoinCode, "-") {
		t.Fatalf("code inattendu: %q", resultat.JoinCode)
	}
	if reader.regenerated != resultat.JoinCode {
		t.Fatal("le code renvoyé doit être celui enregistré")
	}
	if !resultat.ExpiresAt.After(time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("expiration inattendue: %v", resultat.ExpiresAt)
	}
}

func TestRegenerateClassJoinCodeRefuseUneClasseEtrangere(t *testing.T) {
	reader := &classDetailReaderStub{err: ErrTeacherCourseNotFound}
	service, err := NewRegenerateClassJoinCode(reader)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(context.Background(), teacherPrincipal(), detailAutreID); !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("erreur = %v, attendue classe introuvable", err)
	}
}

func TestRegenerateClassJoinCodeExigeLeRoleProfesseur(t *testing.T) {
	service, err := NewRegenerateClassJoinCode(&classDetailReaderStub{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		detailClassID,
	); !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("erreur = %v, attendu rôle professeur", err)
	}
}
