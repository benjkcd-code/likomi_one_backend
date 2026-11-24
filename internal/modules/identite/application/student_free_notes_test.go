package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	freeNoteSubjectID = "bb111111-1111-4111-8111-111111111111"
	freeNoteChapterID = "cc111111-1111-4111-8111-111111111111"
	freeNoteLessonID  = "dd111111-1111-4111-8111-111111111111"
	freeNoteID        = "ee111111-1111-4111-8111-111111111111"
)

type studentFreeNoteRepositoryStub struct {
	input      StudentFreeNoteInput
	noteID     string
	userID     domaine.UserID
	calls      int
	listResult []StudentFreeNote
	err        error
}

func (stub *studentFreeNoteRepositoryStub) ListStudentFreeNotes(
	_ context.Context,
	userID domaine.UserID,
) ([]StudentFreeNote, error) {
	stub.calls++
	stub.userID = userID
	return stub.listResult, stub.err
}

func (stub *studentFreeNoteRepositoryStub) CreateStudentFreeNote(
	_ context.Context,
	userID domaine.UserID,
	input StudentFreeNoteInput,
) (StudentFreeNote, error) {
	stub.calls++
	stub.userID = userID
	stub.input = input
	return StudentFreeNote{ID: freeNoteID, Content: input.Content}, stub.err
}

func (stub *studentFreeNoteRepositoryStub) UpdateStudentFreeNote(
	_ context.Context,
	userID domaine.UserID,
	noteID string,
	input StudentFreeNoteInput,
) (StudentFreeNote, error) {
	stub.calls++
	stub.userID = userID
	stub.noteID = noteID
	stub.input = input
	return StudentFreeNote{ID: noteID, Content: input.Content}, stub.err
}

func (stub *studentFreeNoteRepositoryStub) DeleteStudentFreeNote(
	_ context.Context,
	userID domaine.UserID,
	noteID string,
) error {
	stub.calls++
	stub.userID = userID
	stub.noteID = noteID
	return stub.err
}

func TestStudentFreeNotesValidateOwnershipAndFlutterTextRanges(t *testing.T) {
	repository := &studentFreeNoteRepositoryStub{}
	service, err := NewStudentFreeNotes(repository)
	if err != nil {
		t.Fatal(err)
	}

	input := StudentFreeNoteInput{
		Content:        " A😀B  ",
		ClassSubjectID: freeNoteSubjectID,
		ChapterID:      freeNoteChapterID,
		LessonID:       freeNoteLessonID,
		BoldRanges:     []StudentFreeNoteBoldRange{{Start: 1, End: 3}},
	}
	note, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		input,
	)
	if err != nil {
		t.Fatalf("Create() erreur inattendue: %v", err)
	}
	if note.ID != freeNoteID ||
		repository.calls != 1 ||
		repository.userID.String() != testUserID ||
		repository.input.Content != " A😀B  " ||
		len(repository.input.BoldRanges) != 1 {
		t.Fatalf("note créée inattendue: note=%+v repository=%+v", note, repository)
	}
}

func TestStudentFreeNotesRejectInvalidAssociationsAndOtherRoles(t *testing.T) {
	repository := &studentFreeNoteRepositoryStub{}
	service, err := NewStudentFreeNotes(repository)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		principal Principal
		input     StudentFreeNoteInput
		wantErr   error
	}{
		{
			name:      "rôle professeur",
			principal: authenticatedPrincipal(testUserID, domaine.RoleTeacher),
			input:     StudentFreeNoteInput{Content: "Texte"},
			wantErr:   ErrStudentRoleRequired,
		},
		{
			name:      "chapitre sans matière",
			principal: authenticatedPrincipal(testUserID, domaine.RoleStudent),
			input:     StudentFreeNoteInput{Content: "Texte", ChapterID: freeNoteChapterID},
			wantErr:   ErrInvalidStudentFreeNote,
		},
		{
			name:      "plage hors du texte UTF-16",
			principal: authenticatedPrincipal(testUserID, domaine.RoleStudent),
			input: StudentFreeNoteInput{
				Content:    "😀",
				BoldRanges: []StudentFreeNoteBoldRange{{Start: 0, End: 3}},
			},
			wantErr: ErrInvalidStudentFreeNote,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := service.Create(context.Background(), testCase.principal, testCase.input)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("Create() = %v, attendu %v", err, testCase.wantErr)
			}
		})
	}
	if repository.calls != 0 {
		t.Fatalf("une requête invalide ne doit pas atteindre le repository: %d appels", repository.calls)
	}
}
