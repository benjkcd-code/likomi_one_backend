package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	syllabusClassID   = "aa111111-1111-4111-8111-111111111111"
	syllabusSubjectID = "bb111111-1111-4111-8111-111111111111"
)

type classSyllabusWriterStub struct {
	called  bool
	teacher domaine.UserID
	classID string
	subject string
	input   NormalizedClassSyllabus
	err     error
}

func (s *classSyllabusWriterStub) SaveClassSyllabus(
	_ context.Context,
	teacherID domaine.UserID,
	classID, subjectID string,
	input NormalizedClassSyllabus,
) error {
	s.called = true
	s.teacher = teacherID
	s.classID = classID
	s.subject = subjectID
	s.input = input
	return s.err
}

func TestSaveTeacherClassSyllabusNormalizesAndPersistsScheduleAndChapters(t *testing.T) {
	writer := &classSyllabusWriterStub{}
	service, err := NewSaveTeacherClassSyllabus(writer)
	if err != nil {
		t.Fatal(err)
	}
	thursday := "thursday"
	scheduledOn := "2026-11-26"

	err = service.Execute(
		context.Background(),
		teacherPrincipal(),
		syllabusClassID,
		syllabusSubjectID,
		ClassSyllabusInput{
			Slots: []ClassScheduleSlotInput{
				{Day: "monday", Time: " 8h – 10h ", Room: " B12 "},
				{Day: "tuesday", Time: "8h - 9h"},
				{Day: "wednesday", Time: "9h - 10h"},
				{Day: "thursday", Time: "10h - 11h"},
				{Day: "vendredi", Time: "14h - 16h"},
				{Day: "samedi", Time: "9h - 10h"},
				{Day: "sunday", Time: "10h - 11h"},
			},
			Chapters: []SyllabusChapterInput{
				{
					Title:              " Fonctions affines ",
					Page:               "p. 108 – 130",
					Note:               " À revoir ",
					Subtitles:          []string{" 1.1 Définition ", "1.2 Exemple"},
					CompletedSubtitles: []string{"1.2 Exemple"},
					CompletedSubtitlesOn: map[string]string{
						"1.2 Exemple": "2026-11-25",
					},
					AttachmentIDs: []string{"CC111111-1111-4111-8111-111111111111"},
					CourseIDs:     []string{"DD111111-1111-4111-8111-111111111111"},
					Weekday:       &thursday,
					ScheduledOn:   &scheduledOn,
				},
				{Title: "Équations"},
			},
		},
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if !writer.called || writer.classID != syllabusClassID || writer.subject != syllabusSubjectID {
		t.Fatal("le syllabus normalisé n'a pas été envoyé au repository")
	}
	if len(writer.input.Slots) != 7 ||
		writer.input.Slots[0].Weekday != 1 ||
		writer.input.Slots[0].Time != "8h – 10h" ||
		writer.input.Slots[0].Room != "B12" ||
		writer.input.Slots[5].Weekday != 6 ||
		writer.input.Slots[6].Weekday != 7 {
		t.Fatalf("créneaux inattendus: %+v", writer.input.Slots)
	}
	if len(writer.input.Chapters) != 2 ||
		writer.input.Chapters[0].Title != "Fonctions affines" ||
		writer.input.Chapters[0].Page != "p. 108 – 130" ||
		writer.input.Chapters[0].Note != "À revoir" ||
		writer.input.Chapters[0].FirstPage == nil ||
		*writer.input.Chapters[0].FirstPage != 108 ||
		writer.input.Chapters[0].LastPage == nil ||
		*writer.input.Chapters[0].LastPage != 130 ||
		len(writer.input.Chapters[0].Subtitles) != 2 ||
		writer.input.Chapters[0].Subtitles[0] != "1.1 Définition" ||
		len(writer.input.Chapters[0].CompletedSubtitles) != 1 ||
		writer.input.Chapters[0].CompletedSubtitles[0] != "1.2 Exemple" ||
		!writer.input.Chapters[0].CompletedSubtitlesOn["1.2 Exemple"].Equal(
			time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		) ||
		writer.input.Chapters[0].Weekday == nil ||
		*writer.input.Chapters[0].Weekday != 4 ||
		writer.input.Chapters[0].ScheduledOn == nil ||
		!writer.input.Chapters[0].ScheduledOn.Equal(
			time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC),
		) {
		t.Fatalf("chapitres inattendus: %+v", writer.input.Chapters)
	}
	if len(writer.input.Chapters[0].AttachmentIDs) != 1 ||
		writer.input.Chapters[0].AttachmentIDs[0] != "cc111111-1111-4111-8111-111111111111" {
		t.Fatalf("identifiants de ressources inattendus: %+v", writer.input.Chapters[0].AttachmentIDs)
	}
	if len(writer.input.Chapters[0].CourseIDs) != 1 ||
		writer.input.Chapters[0].CourseIDs[0] != "dd111111-1111-4111-8111-111111111111" {
		t.Fatalf("identifiants de cours inattendus: %+v", writer.input.Chapters[0].CourseIDs)
	}
}

func TestNormalizeTeacherSyllabusAcceptsVisibleScheduleAndChapterValues(t *testing.T) {
	weekday := "monday"
	scheduledOn := "2026-12-14"
	_, err := normaliserSyllabus(ClassSyllabusInput{
		Slots: []ClassScheduleSlotInput{
			{Day: "monday", Time: "8h30 – 10h45", Room: "6e"},
		},
		Chapters: []SyllabusChapterInput{
			{
				Title:       "Fonction",
				Subtitles:   []string{"1.1.Definition"},
				Weekday:     &weekday,
				ScheduledOn: &scheduledOn,
			},
		},
	})
	if err != nil {
		t.Fatalf("les valeurs visibles dans la capture doivent être acceptées: %v", err)
	}
}

func TestNormalizeTeacherSyllabusReportsInvalidFieldWithoutInputValues(t *testing.T) {
	_, err := normaliserSyllabus(ClassSyllabusInput{
		Slots: []ClassScheduleSlotInput{
			{Day: "monday", Time: "après-midi", Room: "6e"},
		},
	})
	if !errors.Is(err, ErrInvalidTeacherSyllabus) {
		t.Fatalf("erreur = %v, attendu ErrInvalidTeacherSyllabus", err)
	}
	if got, want := err.Error(), ErrInvalidTeacherSyllabus.Error()+": slots.time"; got != want {
		t.Fatalf("erreur = %q, attendu %q", got, want)
	}
}

func TestSaveTeacherClassSyllabusRejectsInvalidInputBeforePersistence(t *testing.T) {
	for _, test := range []struct {
		name  string
		input ClassSyllabusInput
	}{
		{
			name: "jour inconnu",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{{Day: "holiday"}},
			},
		},
		{
			name: "jour en double",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{
					{Day: "monday"},
					{Day: "lundi"},
				},
			},
		},
		{
			name: "horaire vide",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{{Day: "monday"}},
			},
		},
		{
			name: "horaire mal formé",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{{Day: "monday", Time: "après-midi"}},
			},
		},
		{
			name: "horaire hors limites",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{{Day: "monday", Time: "25h – 27h"}},
			},
		},
		{
			name: "fin avant début",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{{Day: "monday", Time: "12h – 10h"}},
			},
		},
		{
			name: "plage de pages invalide",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{
					{Title: "Chapitre", Page: "page inconnue"},
				},
			},
		},
		{
			name: "titre trop court",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{Title: "x"}},
			},
		},
		{
			name: "identifiant de ressource invalide",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{
					{Title: "Chapitre", AttachmentIDs: []string{"invalid"}},
				},
			},
		},
		{
			name: "identifiant de cours invalide",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title:     "Chapitre",
					CourseIDs: []string{"invalid"},
				}},
			},
		},
		{
			name: "cours répété",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title: "Chapitre",
					CourseIDs: []string{
						"dd111111-1111-4111-8111-111111111111",
						"DD111111-1111-4111-8111-111111111111",
					},
				}},
			},
		},
		{
			name: "ressource répétée",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{
					{
						Title: "Chapitre",
						AttachmentIDs: []string{
							"cc111111-1111-4111-8111-111111111111",
							"CC111111-1111-4111-8111-111111111111",
						},
					},
				},
			},
		},
		{
			name: "trop de ressources",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title:         "Chapitre",
					AttachmentIDs: make([]string, maxSyllabusAttachments+1),
				}},
			},
		},
		{
			name: "sous-titre dupliqué",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title:     "Chapitre",
					Subtitles: []string{"Définition", " définition "},
				}},
			},
		},
		{
			name: "sous-titre terminé absent du chapitre",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title:              "Chapitre",
					Subtitles:          []string{"Définition"},
					CompletedSubtitles: []string{"Exercices"},
				}},
			},
		},
		{
			name: "date de sous-titre terminé invalide",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title:                "Chapitre",
					Subtitles:            []string{"Définition"},
					CompletedSubtitles:   []string{"Définition"},
					CompletedSubtitlesOn: map[string]string{"Définition": "25/11/2026"},
				}},
			},
		},
		{
			name: "date pour un sous-titre non terminé",
			input: ClassSyllabusInput{
				Chapters: []SyllabusChapterInput{{
					Title:                "Chapitre",
					Subtitles:            []string{"Définition"},
					CompletedSubtitlesOn: map[string]string{"Définition": "2026-11-25"},
				}},
			},
		},
		{
			name: "date prévue incompatible avec le jour",
			input: ClassSyllabusInput{
				Slots: []ClassScheduleSlotInput{{Day: "monday", Time: "8h – 9h"}},
				Chapters: []SyllabusChapterInput{{
					Title:       "Chapitre",
					Weekday:     stringPointer("monday"),
					ScheduledOn: stringPointer("2026-11-26"),
				}},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			writer := &classSyllabusWriterStub{}
			service, err := NewSaveTeacherClassSyllabus(writer)
			if err != nil {
				t.Fatal(err)
			}
			err = service.Execute(
				context.Background(),
				teacherPrincipal(),
				syllabusClassID,
				syllabusSubjectID,
				test.input,
			)
			if !errors.Is(err, ErrInvalidTeacherSyllabus) {
				t.Fatalf("Execute() = %v, attendu ErrInvalidTeacherSyllabus", err)
			}
			if writer.called {
				t.Fatal("un input invalide ne doit pas parvenir au repository")
			}
		})
	}
}

func TestSaveTeacherClassSyllabusAllowsChapterDayWithoutScheduleSlot(t *testing.T) {
	writer := &classSyllabusWriterStub{}
	service, err := NewSaveTeacherClassSyllabus(writer)
	if err != nil {
		t.Fatal(err)
	}
	weekday := "wednesday"
	scheduledOn := "2026-11-25"

	err = service.Execute(
		context.Background(),
		teacherPrincipal(),
		syllabusClassID,
		syllabusSubjectID,
		ClassSyllabusInput{
			Slots: []ClassScheduleSlotInput{},
			Chapters: []SyllabusChapterInput{{
				Title:       "Fonctions affines",
				Weekday:     &weekday,
				ScheduledOn: &scheduledOn,
			}},
		},
	)
	if err != nil {
		t.Fatalf("Execute() erreur inattendue: %v", err)
	}
	if !writer.called ||
		len(writer.input.Slots) != 0 ||
		len(writer.input.Chapters) != 1 ||
		writer.input.Chapters[0].Weekday == nil ||
		*writer.input.Chapters[0].Weekday != 3 ||
		writer.input.Chapters[0].ScheduledOn == nil ||
		!writer.input.Chapters[0].ScheduledOn.Equal(
			time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		) {
		t.Fatalf("chapitre sans créneau hebdomadaire inattendu: %+v", writer.input)
	}
}

func TestSaveTeacherClassSyllabusRequiresTeacherAndValidIdentifiers(t *testing.T) {
	writer := &classSyllabusWriterStub{}
	service, err := NewSaveTeacherClassSyllabus(writer)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		syllabusClassID,
		syllabusSubjectID,
		ClassSyllabusInput{},
	); !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("Execute() = %v, attendu ErrTeacherRoleRequired", err)
	}
	if err := service.Execute(
		context.Background(),
		teacherPrincipal(),
		"not-a-uuid",
		syllabusSubjectID,
		ClassSyllabusInput{},
	); !errors.Is(err, ErrTeacherCourseNotFound) {
		t.Fatalf("Execute() = %v, attendu ErrTeacherCourseNotFound", err)
	}
	if writer.called {
		t.Fatal("une requête refusée ne doit pas parvenir au repository")
	}
}
