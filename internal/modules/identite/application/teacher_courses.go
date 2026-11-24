package application

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidTeacherCourse          = errors.New("les informations du cours sont invalides")
	ErrTeacherCourseNotFound         = errors.New("le cours est introuvable")
	ErrTeacherCourseClassNotAssigned = errors.New("la classe n'est pas rattachée au professeur")
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

const (
	maxCourseSections        = 30
	maxCourseSectionBlocks   = 100
	maxCourseTitleLength     = 200
	maxCourseBlockTextLength = 5000
	maxCourseAttachment      = 255
	maxCourseAnswerLength    = 2000
)

var courseBlockKinds = map[string]bool{
	"heading":   true,
	"paragraph": true,
	"image":     true,
	"pdf":       true,
	"link":      true,
	"exercise":  true,
}

// CourseBlock est une feuille de contenu : un titre, un paragraphe, une image,
// un PDF, un lien ou un exercice.
type CourseBlock struct {
	Kind       string
	Text       string
	Attachment string
	Answer     string
}

// CourseSection regroupe les blocs d'une même partie du cours.
type CourseSection struct {
	Title  string
	Blocks []CourseBlock
}

// TeacherCourse est un cours préparé par un professeur, avec ses sections.
type TeacherCourse struct {
	ID        string
	ClassID   string
	Title     string
	Validated bool
	Sections  []CourseSection
	SourceIDs []string
}

// TeacherCourseInput décrit le cours à enregistrer.
type TeacherCourseInput struct {
	ClassID   string
	Title     string
	Validated bool
	Sections  []CourseSection
	SourceIDs []string
}

type TeacherCourseReader interface {
	ListTeacherCourses(context.Context, domaine.UserID) ([]TeacherCourse, error)
}

type TeacherCourseWriter interface {
	CreateTeacherCourse(context.Context, domaine.UserID, TeacherCourseInput) (TeacherCourse, error)
	UpdateTeacherCourse(context.Context, domaine.UserID, string, TeacherCourseInput) (TeacherCourse, error)
}

// ListTeacherCourses renvoie les cours préparés par le professeur connecté.
type ListTeacherCourses struct {
	reader TeacherCourseReader
}

func NewListTeacherCourses(reader TeacherCourseReader) (*ListTeacherCourses, error) {
	if reader == nil {
		return nil, errors.New("le lecteur des cours professeur est requis")
	}
	return &ListTeacherCourses{reader: reader}, nil
}

func (uc *ListTeacherCourses) Execute(ctx context.Context, principal Principal) ([]TeacherCourse, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return nil, ErrTeacherRoleRequired
	}
	courses, err := uc.reader.ListTeacherCourses(ctx, principal.UserID())
	if err != nil {
		return nil, err
	}
	if courses == nil {
		courses = []TeacherCourse{}
	}
	return courses, nil
}

// SaveTeacherCourse crée un cours, ou remplace le contenu d'un cours existant.
type SaveTeacherCourse struct {
	writer TeacherCourseWriter
}

func NewSaveTeacherCourse(writer TeacherCourseWriter) (*SaveTeacherCourse, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur de cours professeur est requis")
	}
	return &SaveTeacherCourse{writer: writer}, nil
}

func (uc *SaveTeacherCourse) Execute(
	ctx context.Context,
	principal Principal,
	courseID string,
	input TeacherCourseInput,
) (TeacherCourse, error) {
	if !principal.IsAuthenticated() {
		return TeacherCourse{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return TeacherCourse{}, ErrTeacherRoleRequired
	}
	normalized, err := normaliserCours(input)
	if err != nil {
		return TeacherCourse{}, err
	}

	courseID = strings.TrimSpace(courseID)
	if courseID == "" {
		if !uuidPattern.MatchString(normalized.ClassID) {
			return TeacherCourse{}, ErrInvalidTeacherCourse
		}
		return uc.writer.CreateTeacherCourse(ctx, principal.UserID(), normalized)
	}
	if !uuidPattern.MatchString(courseID) {
		return TeacherCourse{}, ErrTeacherCourseNotFound
	}
	if normalized.ClassID != "" && !uuidPattern.MatchString(normalized.ClassID) {
		return TeacherCourse{}, ErrInvalidTeacherCourse
	}
	return uc.writer.UpdateTeacherCourse(ctx, principal.UserID(), courseID, normalized)
}

func normaliserCours(input TeacherCourseInput) (TeacherCourseInput, error) {
	input.ClassID = strings.TrimSpace(input.ClassID)
	input.Title = strings.TrimSpace(input.Title)
	if !longueurValide(input.Title, 1, maxCourseTitleLength) ||
		len(input.Sections) > maxCourseSections {
		return TeacherCourseInput{}, ErrInvalidTeacherCourse
	}

	sections := make([]CourseSection, 0, len(input.Sections))
	for _, section := range input.Sections {
		title := strings.TrimSpace(section.Title)
		if !longueurValide(title, 1, maxCourseTitleLength) ||
			len(section.Blocks) > maxCourseSectionBlocks {
			return TeacherCourseInput{}, ErrInvalidTeacherCourse
		}
		blocks := make([]CourseBlock, 0, len(section.Blocks))
		for _, block := range section.Blocks {
			normalized, ok := normaliserBloc(block)
			if !ok {
				return TeacherCourseInput{}, ErrInvalidTeacherCourse
			}
			blocks = append(blocks, normalized)
		}
		sections = append(sections, CourseSection{Title: title, Blocks: blocks})
	}
	input.Sections = sections
	sourceIDs, err := SourceIDsValides(input.SourceIDs)
	if err != nil {
		return TeacherCourseInput{}, err
	}
	input.SourceIDs = sourceIDs
	return input, nil
}

func normaliserBloc(block CourseBlock) (CourseBlock, bool) {
	kind := strings.TrimSpace(block.Kind)
	if !courseBlockKinds[kind] {
		return CourseBlock{}, false
	}
	normalized := CourseBlock{
		Kind:       kind,
		Text:       strings.TrimSpace(block.Text),
		Attachment: strings.TrimSpace(block.Attachment),
		Answer:     strings.TrimSpace(block.Answer),
	}
	if utf8.RuneCountInString(normalized.Text) > maxCourseBlockTextLength ||
		utf8.RuneCountInString(normalized.Attachment) > maxCourseAttachment ||
		utf8.RuneCountInString(normalized.Answer) > maxCourseAnswerLength {
		return CourseBlock{}, false
	}
	if normalized.Text == "" && normalized.Attachment == "" && normalized.Answer == "" {
		return CourseBlock{}, false
	}
	return normalized, true
}

func longueurValide(value string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minimum && length <= maximum
}
