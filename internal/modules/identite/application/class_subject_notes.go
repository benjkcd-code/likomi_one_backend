package application

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var ErrInvalidTeacherSubjectNote = errors.New("la note de matière est invalide")

const maxTeacherSubjectNoteLength = 4000

type SharedClassSubjectNote struct {
	ClassSubjectID string
	ClassID        string
	ClassName      string
	Subject        string
	Teacher        string
	Content        string
	UpdatedAt      time.Time
}

type TeacherClassSubjectNoteWriter interface {
	SaveTeacherClassSubjectNote(
		context.Context,
		domaine.UserID,
		string,
		string,
		string,
	) error
}

type SaveTeacherClassSubjectNote struct {
	writer TeacherClassSubjectNoteWriter
}

func NewSaveTeacherClassSubjectNote(
	writer TeacherClassSubjectNoteWriter,
) (*SaveTeacherClassSubjectNote, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur des notes de matière est requis")
	}
	return &SaveTeacherClassSubjectNote{writer: writer}, nil
}

func (uc *SaveTeacherClassSubjectNote) Execute(
	ctx context.Context,
	principal Principal,
	classID, subjectID, content string,
) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return ErrTeacherRoleRequired
	}
	classID = strings.TrimSpace(classID)
	subjectID = strings.TrimSpace(subjectID)
	content = strings.TrimSpace(content)
	if !uuidPattern.MatchString(classID) ||
		!uuidPattern.MatchString(subjectID) ||
		!utf8.ValidString(content) ||
		utf8.RuneCountInString(content) > maxTeacherSubjectNoteLength {
		return ErrInvalidTeacherSubjectNote
	}
	return uc.writer.SaveTeacherClassSubjectNote(
		ctx,
		principal.UserID(),
		classID,
		subjectID,
		content,
	)
}

type StudentSharedClassSubjectNoteReader interface {
	ListStudentSharedClassSubjectNotes(
		context.Context,
		domaine.UserID,
	) ([]SharedClassSubjectNote, error)
}

type ListStudentSharedClassSubjectNotes struct {
	reader StudentSharedClassSubjectNoteReader
}

func NewListStudentSharedClassSubjectNotes(
	reader StudentSharedClassSubjectNoteReader,
) (*ListStudentSharedClassSubjectNotes, error) {
	if reader == nil {
		return nil, errors.New("le lecteur des notes partagées est requis")
	}
	return &ListStudentSharedClassSubjectNotes{reader: reader}, nil
}

func (uc *ListStudentSharedClassSubjectNotes) Execute(
	ctx context.Context,
	principal Principal,
) ([]SharedClassSubjectNote, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return nil, ErrStudentRoleRequired
	}
	notes, err := uc.reader.ListStudentSharedClassSubjectNotes(
		ctx,
		principal.UserID(),
	)
	if err != nil {
		return nil, err
	}
	if notes == nil {
		return []SharedClassSubjectNote{}, nil
	}
	return notes, nil
}
