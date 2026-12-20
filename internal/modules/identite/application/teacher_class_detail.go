package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

// ClassChapterDetail décrit un chapitre du programme d'une matière.
type ClassChapterDetail struct {
	ID                   string
	Title                string
	FirstPage            *int
	LastPage             *int
	Page                 string
	Note                 string
	Subtitles            []string
	CompletedSubtitles   []string
	CompletedSubtitlesOn map[string]time.Time
	Attachments          []ClassChapterAttachment
	Courses              []ClassChapterCourse
	Weekday              *int16
	ScheduledOn          *time.Time
}

type ClassChapterAttachment struct {
	ID    string
	Title string
	Kind  string
}

type ClassChapterCourse struct {
	ID    string
	Title string
}

// ClassSlotDetail décrit un créneau hebdomadaire récurrent.
type ClassSlotDetail struct {
	// Day vaut lun., mar., mer., jeu. ou ven.
	Day  string
	Time string
	Room string
}

// ClassSubjectDetail décrit une matière de la classe et son programme.
type ClassSubjectDetail struct {
	ID                 string
	Name               string
	Teacher            string
	Note               string
	AnnualHours        *int
	ScheduleConfigured bool
	Chapters           []ClassChapterDetail
	Slots              []ClassSlotDetail
}

// ClassLessonDetail décrit une séance planifiée de la classe.
type ClassLessonDetail struct {
	ID        string
	Title     string
	StartsAt  time.Time
	EndsAt    time.Time
	Room      string
	Chapter   string
	Published bool
}

// TeacherClassDetail est le détail complet d'une classe du professeur.
//
// Les champs Room, Schedule, Chapter et NextLesson sont dérivés de la prochaine
// séance réellement planifiée : ils restent nuls tant qu'aucune séance n'existe,
// plutôt que d'afficher une valeur inventée.
type TeacherClassDetail struct {
	ID         string
	Name       string
	Level      string
	SchoolName string

	StudentCount int
	MaleCount    int
	FemaleCount  int
	AnnualHours  *int

	// JoinCode est le code de rattachement en clair, réaffichable au professeur
	// propriétaire. Il est nul pour une classe créée avant le stockage en clair :
	// il faut alors le régénérer.
	JoinCode *string

	Subject    string
	Room       *string
	Schedule   *string
	Chapter    *string
	NextLesson *string

	Subjects []ClassSubjectDetail
	Lessons  []ClassLessonDetail
}

// ClassDetailRecord est le résultat brut d'une lecture de classe.
type ClassDetailRecord struct {
	ID           string
	Name         string
	Level        string
	SchoolName   string
	StudentCount int
	MaleCount    int
	FemaleCount  int
	AnnualHours  *int
	JoinCode     *string

	Subjects           []SubjectRecord
	Chapters           []ChapterRecord
	ScheduleSlots      []ScheduleSlotRecord
	ChapterAttachments []ChapterAttachmentRecord
	ChapterCourses     []ChapterCourseRecord
	Lessons            []LessonRecord
}

// SubjectRecord décrit une matière lue en base.
type SubjectRecord struct {
	ID                 string
	Name               string
	TeacherName        string
	Note               string
	AnnualHours        *int
	ScheduleConfigured bool
}

// ChapterRecord décrit un chapitre et la matière à laquelle il appartient.
type ChapterRecord struct {
	ID                   string
	ClassSubjectID       string
	Title                string
	FirstPage            *int
	LastPage             *int
	Page                 string
	Note                 string
	Subtitles            []string
	CompletedSubtitles   []string
	CompletedSubtitlesOn map[string]time.Time
	Weekday              *int16
	ScheduledOn          *time.Time
}

type ChapterAttachmentRecord struct {
	ChapterID  string
	DocumentID string
	Title      string
	Kind       string
}

type ChapterCourseRecord struct {
	ChapterID string
	CourseID  string
	Title     string
}

type ScheduleSlotRecord struct {
	ClassSubjectID string
	Weekday        int16
	Time           string
	Room           string
}

// LessonRecord décrit une séance lue en base.
type LessonRecord struct {
	ID             string
	ClassSubjectID string
	Title          string
	StartsAt       time.Time
	EndsAt         time.Time
	Room           string
	ChapterTitle   string
	Status         string
}

// TeacherClassDetailReader lit le détail d'une classe appartenant au professeur.
type TeacherClassDetailReader interface {
	ReadTeacherClassDetail(context.Context, domaine.UserID, string) (ClassDetailRecord, error)
	// RegenerateClassJoinCode génère un nouveau code, met à jour l'empreinte et
	// renvoie le code en clair à afficher une nouvelle fois.
	RegenerateClassJoinCode(context.Context, domaine.UserID, string, string, string, time.Time) (string, time.Time, error)
}

// GetTeacherClassDetail renvoie le détail d'une classe gérée par le professeur.
type GetTeacherClassDetail struct {
	reader TeacherClassDetailReader
}

func NewGetTeacherClassDetail(reader TeacherClassDetailReader) (*GetTeacherClassDetail, error) {
	if reader == nil {
		return nil, errors.New("le lecteur du détail de classe est requis")
	}
	return &GetTeacherClassDetail{reader: reader}, nil
}

func (uc *GetTeacherClassDetail) Execute(
	ctx context.Context,
	principal Principal,
	classID string,
) (TeacherClassDetail, error) {
	if !principal.IsAuthenticated() {
		return TeacherClassDetail{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return TeacherClassDetail{}, ErrTeacherRoleRequired
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return TeacherClassDetail{}, ErrTeacherCourseNotFound
	}
	record, err := uc.reader.ReadTeacherClassDetail(ctx, principal.UserID(), classID)
	if err != nil {
		return TeacherClassDetail{}, err
	}
	return construitDetail(record), nil
}

// RegenerateClassJoinCode produit un nouveau code de rattachement pour une
// classe du professeur et le renvoie en clair.
type RegenerateClassJoinCode struct {
	reader TeacherClassDetailReader
	clock  func() time.Time
}

func NewRegenerateClassJoinCode(
	reader TeacherClassDetailReader,
) (*RegenerateClassJoinCode, error) {
	if reader == nil {
		return nil, errors.New("le lecteur du détail de classe est requis")
	}
	return &RegenerateClassJoinCode{reader: reader, clock: time.Now}, nil
}

// JoinCodeResult est le code régénéré et sa date d'expiration.
type JoinCodeResult struct {
	JoinCode  string
	ExpiresAt time.Time
}

func (uc *RegenerateClassJoinCode) Execute(
	ctx context.Context,
	principal Principal,
	classID string,
) (JoinCodeResult, error) {
	if !principal.IsAuthenticated() {
		return JoinCodeResult{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return JoinCodeResult{}, ErrTeacherRoleRequired
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return JoinCodeResult{}, ErrTeacherCourseNotFound
	}
	code, hash, err := domaine.GenerateClassJoinCode()
	if err != nil {
		return JoinCodeResult{}, fmt.Errorf("générer le code de classe: %w", err)
	}
	expiresAt := uc.clock().UTC().Add(joinCodeValidity)
	stored, storedExpiry, err := uc.reader.RegenerateClassJoinCode(
		ctx,
		principal.UserID(),
		classID,
		code,
		hash,
		expiresAt,
	)
	if err != nil {
		return JoinCodeResult{}, err
	}
	return JoinCodeResult{JoinCode: stored, ExpiresAt: storedExpiry}, nil
}

// joinCodeValidity borne la durée de vie d'un code de classe.
const joinCodeValidity = 90 * 24 * time.Hour

// construitDetail organise les lignes lues et dérive les champs d'affichage.
func construitDetail(record ClassDetailRecord) TeacherClassDetail {
	chapitresParMatiere := make(map[string][]ClassChapterDetail, len(record.Subjects))
	attachmentsParChapitre := make(map[string][]ClassChapterAttachment, len(record.ChapterAttachments))
	for _, attachment := range record.ChapterAttachments {
		attachmentsParChapitre[attachment.ChapterID] = append(
			attachmentsParChapitre[attachment.ChapterID],
			ClassChapterAttachment{
				ID:    attachment.DocumentID,
				Title: attachment.Title,
				Kind:  attachment.Kind,
			},
		)
	}
	coursParChapitre := make(map[string][]ClassChapterCourse, len(record.ChapterCourses))
	for _, course := range record.ChapterCourses {
		coursParChapitre[course.ChapterID] = append(
			coursParChapitre[course.ChapterID],
			ClassChapterCourse{ID: course.CourseID, Title: course.Title},
		)
	}
	for _, chapitre := range record.Chapters {
		attachments := attachmentsParChapitre[chapitre.ID]
		if attachments == nil {
			attachments = []ClassChapterAttachment{}
		}
		courses := coursParChapitre[chapitre.ID]
		if courses == nil {
			courses = []ClassChapterCourse{}
		}
		chapitresParMatiere[chapitre.ClassSubjectID] = append(
			chapitresParMatiere[chapitre.ClassSubjectID],
			ClassChapterDetail{
				ID:        chapitre.ID,
				Title:     chapitre.Title,
				FirstPage: chapitre.FirstPage,
				LastPage:  chapitre.LastPage,
				Page:      chapitre.Page,
				Note:      chapitre.Note,
				Subtitles: append([]string(nil), chapitre.Subtitles...),
				CompletedSubtitles: append(
					[]string(nil),
					chapitre.CompletedSubtitles...,
				),
				CompletedSubtitlesOn: chapitre.CompletedSubtitlesOn,
				Attachments:          attachments,
				Courses:              courses,
				Weekday:              chapitre.Weekday,
				ScheduledOn:          chapitre.ScheduledOn,
			},
		)
	}

	creneauxParMatiere := make(map[string][]ClassSlotDetail, len(record.Subjects))
	horairesRecurrentParMatiere := make(map[string]bool, len(record.Subjects))
	for _, creneau := range record.ScheduleSlots {
		if jour := libelleJourSemaine(creneau.Weekday); jour != "" {
			horairesRecurrentParMatiere[creneau.ClassSubjectID] = true
			creneauxParMatiere[creneau.ClassSubjectID] = append(
				creneauxParMatiere[creneau.ClassSubjectID],
				ClassSlotDetail{
					Day:  jour,
					Time: creneau.Time,
					Room: strings.TrimSpace(creneau.Room),
				},
			)
		}
	}
	vus := make(map[string]map[string]struct{}, len(record.Subjects))
	horairesConfigurés := make(map[string]bool, len(record.Subjects))
	for _, matiere := range record.Subjects {
		horairesConfigurés[matiere.ID] = matiere.ScheduleConfigured
	}
	for _, seance := range record.Lessons {
		if horairesConfigurés[seance.ClassSubjectID] ||
			horairesRecurrentParMatiere[seance.ClassSubjectID] {
			continue
		}
		creneau := ClassSlotDetail{
			Day:  jourCourt(seance.StartsAt),
			Time: plageHoraire(seance.StartsAt, seance.EndsAt),
			Room: strings.TrimSpace(seance.Room),
		}
		cle := fmt.Sprintf("%s|%s|%s", creneau.Day, creneau.Time, creneau.Room)
		if vus[seance.ClassSubjectID] == nil {
			vus[seance.ClassSubjectID] = map[string]struct{}{}
		}

		if _, existe := vus[seance.ClassSubjectID][cle]; existe {
			continue
		}
		vus[seance.ClassSubjectID][cle] = struct{}{}
		creneauxParMatiere[seance.ClassSubjectID] = append(
			creneauxParMatiere[seance.ClassSubjectID],
			creneau,
		)
	}

	detail := TeacherClassDetail{
		ID:           record.ID,
		Name:         record.Name,
		Level:        record.Level,
		SchoolName:   record.SchoolName,
		StudentCount: record.StudentCount,
		MaleCount:    record.MaleCount,
		FemaleCount:  record.FemaleCount,
		AnnualHours:  record.AnnualHours,
		JoinCode:     record.JoinCode,
		Subjects:     make([]ClassSubjectDetail, 0, len(record.Subjects)),
		Lessons:      make([]ClassLessonDetail, 0, len(record.Lessons)),
	}
	for _, matiere := range record.Subjects {
		enseignant := strings.TrimSpace(matiere.TeacherName)
		chapitres := chapitresParMatiere[matiere.ID]
		if chapitres == nil {
			chapitres = []ClassChapterDetail{}
		}
		creneaux := creneauxParMatiere[matiere.ID]
		if creneaux == nil {
			creneaux = []ClassSlotDetail{}
		}
		detail.Subjects = append(detail.Subjects, ClassSubjectDetail{
			ID:                 matiere.ID,
			Name:               matiere.Name,
			Teacher:            enseignant,
			Note:               matiere.Note,
			AnnualHours:        matiere.AnnualHours,
			ScheduleConfigured: matiere.ScheduleConfigured,
			Chapters:           chapitres,
			Slots:              creneaux,
		})
		if detail.Subject == "" {
			detail.Subject = matiere.Name
		}
	}

	for _, seance := range record.Lessons {
		detail.Lessons = append(detail.Lessons, ClassLessonDetail{
			ID:        seance.ID,
			Title:     seance.Title,
			StartsAt:  seance.StartsAt,
			EndsAt:    seance.EndsAt,
			Room:      strings.TrimSpace(seance.Room),
			Chapter:   seance.ChapterTitle,
			Published: seance.Status == "published",
		})
	}

	if prochaine, existe := prochaineSeance(record.Lessons, time.Now()); existe {
		detail.NextLesson = textePointeur(dateHeureCourte(prochaine.StartsAt, prochaine.EndsAt))
		if salle := strings.TrimSpace(prochaine.Room); salle != "" {
			detail.Room = textePointeur(salle)
		}
		detail.Schedule = textePointeur(plageJourHeure(prochaine.StartsAt, prochaine.EndsAt))
		if chapitre := strings.TrimSpace(prochaine.ChapterTitle); chapitre != "" {
			detail.Chapter = textePointeur(chapitre)
		}
	}
	return detail
}

func libelleJourSemaine(weekday int16) string {
	switch weekday {
	case 1:
		return "lun."
	case 2:
		return "mar."
	case 3:
		return "mer."
	case 4:
		return "jeu."
	case 5:
		return "ven."
	case 6:
		return "sam."
	case 7:
		return "dim."
	default:
		return ""
	}
}

// prochaineSeance renvoie la première séance dont la fin n'est pas passée.
// Les séances sont déjà triées par date croissante en base.
func prochaineSeance(seances []LessonRecord, maintenant time.Time) (LessonRecord, bool) {
	for _, seance := range seances {
		if seance.EndsAt.After(maintenant) {
			return seance, true
		}
	}
	return LessonRecord{}, false
}

var joursCourts = [...]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."}

func jourCourt(valeur time.Time) string {
	return joursCourts[int(valeur.In(lieuClasse).Weekday())]
}

// lieuClasse est le fuseau de référence des séances, comme pour le tableau de bord.
var lieuClasse = func() *time.Location {
	lieu, err := time.LoadLocation("Africa/Brazzaville")
	if err != nil {
		return time.UTC
	}
	return lieu
}()

func plageHoraire(debut, fin time.Time) string {
	return heureCourte(debut) + " – " + heureCourte(fin)
}

func plageJourHeure(debut, fin time.Time) string {
	return jourCourt(debut) + " " + plageHoraire(debut, fin)
}

func dateHeureCourte(debut, fin time.Time) string {
	local := debut.In(lieuClasse)
	return fmt.Sprintf(
		"%s %d %s · %s",
		jourCourt(debut),
		local.Day(),
		moisCourt(local.Month()),
		plageHoraire(debut, fin),
	)
}

func heureCourte(valeur time.Time) string {
	local := valeur.In(lieuClasse)
	if local.Minute() == 0 {
		return fmt.Sprintf("%dh", local.Hour())
	}
	return fmt.Sprintf("%dh%02d", local.Hour(), local.Minute())
}

var moisCourts = [...]string{
	"janv.", "févr.", "mars", "avr.", "mai", "juin",
	"juil.", "août", "sept.", "oct.", "nov.", "déc.",
}

func moisCourt(mois time.Month) string {
	return moisCourts[int(mois)-1]
}

func textePointeur(valeur string) *string {
	return &valeur
}
