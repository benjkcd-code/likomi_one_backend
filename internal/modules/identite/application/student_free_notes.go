package application

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf16"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidStudentFreeNote                = errors.New("les informations de la note sont invalides")
	ErrStudentFreeNoteNotFound               = errors.New("la note est introuvable")
	ErrStudentFreeNoteAssociationUnavailable = errors.New("le cours ou la leçon n'est pas accessible")
)

const (
	maxStudentFreeNoteContentLength = 4000
	maxStudentFreeNoteBoldRanges    = 100
)

type StudentFreeNoteBoldRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type StudentFreeNote struct {
	ID             string
	Content        string
	ClassSubjectID string
	Subject        string
	ChapterID      string
	ChapterTitle   string
	LessonID       string
	LessonTitle    string
	BoldRanges     []StudentFreeNoteBoldRange
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type StudentFreeNoteInput struct {
	Content        string
	ClassSubjectID string
	ChapterID      string
	LessonID       string
	BoldRanges     []StudentFreeNoteBoldRange
}

type StudentFreeNoteRepository interface {
	ListStudentFreeNotes(context.Context, domaine.UserID) ([]StudentFreeNote, error)
	CreateStudentFreeNote(context.Context, domaine.UserID, StudentFreeNoteInput) (StudentFreeNote, error)
	UpdateStudentFreeNote(context.Context, domaine.UserID, string, StudentFreeNoteInput) (StudentFreeNote, error)
	DeleteStudentFreeNote(context.Context, domaine.UserID, string) error
}

type StudentFreeNotes struct {
	repository StudentFreeNoteRepository
}

func NewStudentFreeNotes(repository StudentFreeNoteRepository) (*StudentFreeNotes, error) {
	if repository == nil {
		return nil, errors.New("le repository des notes libres est requis")
	}
	return &StudentFreeNotes{repository: repository}, nil
}

func (service *StudentFreeNotes) List(
	ctx context.Context,
	principal Principal,
) ([]StudentFreeNote, error) {
	if err := verifyStudentNotePrincipal(principal); err != nil {
		return nil, err
	}
	notes, err := service.repository.ListStudentFreeNotes(ctx, principal.UserID())
	if err != nil {
		return nil, err
	}
	if notes == nil {
		notes = []StudentFreeNote{}
	}
	return notes, nil
}

func (service *StudentFreeNotes) Create(
	ctx context.Context,
	principal Principal,
	input StudentFreeNoteInput,
) (StudentFreeNote, error) {
	if err := verifyStudentNotePrincipal(principal); err != nil {
		return StudentFreeNote{}, err
	}
	input, err := validateStudentFreeNoteInput(input)
	if err != nil {
		return StudentFreeNote{}, err
	}
	return service.repository.CreateStudentFreeNote(ctx, principal.UserID(), input)
}

func (service *StudentFreeNotes) Update(
	ctx context.Context,
	principal Principal,
	noteID string,
	input StudentFreeNoteInput,
) (StudentFreeNote, error) {
	if err := verifyStudentNotePrincipal(principal); err != nil {
		return StudentFreeNote{}, err
	}
	noteID = strings.TrimSpace(noteID)
	if !uuidPattern.MatchString(noteID) {
		return StudentFreeNote{}, ErrStudentFreeNoteNotFound
	}
	input, err := validateStudentFreeNoteInput(input)
	if err != nil {
		return StudentFreeNote{}, err
	}
	return service.repository.UpdateStudentFreeNote(ctx, principal.UserID(), noteID, input)
}

func (service *StudentFreeNotes) Delete(
	ctx context.Context,
	principal Principal,
	noteID string,
) error {
	if err := verifyStudentNotePrincipal(principal); err != nil {
		return err
	}
	noteID = strings.TrimSpace(noteID)
	if !uuidPattern.MatchString(noteID) {
		return ErrStudentFreeNoteNotFound
	}
	return service.repository.DeleteStudentFreeNote(ctx, principal.UserID(), noteID)
}

func verifyStudentNotePrincipal(principal Principal) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return ErrStudentRoleRequired
	}
	return nil
}

func validateStudentFreeNoteInput(input StudentFreeNoteInput) (StudentFreeNoteInput, error) {
	input.ClassSubjectID = strings.TrimSpace(input.ClassSubjectID)
	input.ChapterID = strings.TrimSpace(input.ChapterID)
	input.LessonID = strings.TrimSpace(input.LessonID)
	if input.BoldRanges == nil {
		input.BoldRanges = []StudentFreeNoteBoldRange{}
	}

	if strings.TrimSpace(input.Content) == "" ||
		!longueurValide(input.Content, 1, maxStudentFreeNoteContentLength) ||
		len(input.BoldRanges) > maxStudentFreeNoteBoldRanges {
		return StudentFreeNoteInput{}, ErrInvalidStudentFreeNote
	}
	for _, id := range []string{input.ClassSubjectID, input.ChapterID, input.LessonID} {
		if id != "" && !uuidPattern.MatchString(id) {
			return StudentFreeNoteInput{}, ErrInvalidStudentFreeNote
		}
	}
	if input.ClassSubjectID == "" && (input.ChapterID != "" || input.LessonID != "") {
		return StudentFreeNoteInput{}, ErrInvalidStudentFreeNote
	}

	contentUTF16Length := len(utf16.Encode([]rune(input.Content)))
	for _, value := range input.BoldRanges {
		if value.Start < 0 || value.End <= value.Start || value.End > contentUTF16Length {
			return StudentFreeNoteInput{}, ErrInvalidStudentFreeNote
		}
	}
	return input, nil
}
