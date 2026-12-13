package application

import (
	"context"
	"errors"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const sharingTestClassID = "b1b2c3d4-e5f6-4711-8910-111213141516"
const sharingTestStudentID = "c1b2c3d4-e5f6-4711-8910-111213141516"

type teacherClassDocumentSharingRepositoryStub struct {
	settings TeacherClassDocumentSharingSettings
	userID   domaine.UserID
	classID  string
	readErr  error
	saveErr  error
	reads    int
	saves    int
}

func (s *teacherClassDocumentSharingRepositoryStub) ReadTeacherClassDocumentSharingSettings(
	_ context.Context,
	userID domaine.UserID,
	classID string,
) (TeacherClassDocumentSharingSettings, error) {
	s.reads++
	s.userID = userID
	s.classID = classID
	return s.settings, s.readErr
}

func (s *teacherClassDocumentSharingRepositoryStub) SaveTeacherClassDocumentSharingSettings(
	_ context.Context,
	userID domaine.UserID,
	classID string,
	settings TeacherClassDocumentSharingSettings,
) error {
	s.saves++
	s.userID = userID
	s.classID = classID
	s.settings = settings
	return s.saveErr
}

func TestTeacherClassDocumentSharingReadForwardsClassAndTeacher(t *testing.T) {
	repository := &teacherClassDocumentSharingRepositoryStub{}
	service, err := NewTeacherClassDocumentSharingService(repository)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Read(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		" "+sharingTestClassID+" ",
	)
	if err != nil || repository.reads != 1 || repository.classID != sharingTestClassID ||
		repository.userID.String() != testUserID {
		t.Fatalf("lecture inattendue: err=%v repository=%+v", err, repository)
	}
}

func TestTeacherClassDocumentSharingRequiresAuthenticatedTeacher(t *testing.T) {
	service, err := NewTeacherClassDocumentSharingService(&teacherClassDocumentSharingRepositoryStub{})
	if err != nil {
		t.Fatal(err)
	}
	for _, testCase := range []struct {
		principal Principal
		want      error
	}{
		{principal: Principal{}, want: ErrUnauthenticated},
		{
			principal: authenticatedPrincipal(testUserID, domaine.RoleStudent),
			want:      ErrTeacherRoleRequired,
		},
	} {
		_, err := service.Read(context.Background(), testCase.principal, sharingTestClassID)
		if !errors.Is(err, testCase.want) {
			t.Fatalf("accès non-professeur accepté: erreur=%v attendu=%v", err, testCase.want)
		}
	}
}

func TestTeacherClassDocumentSharingSaveRejectsInvalidSettings(t *testing.T) {
	repository := &teacherClassDocumentSharingRepositoryStub{}
	service, err := NewTeacherClassDocumentSharingService(repository)
	if err != nil {
		t.Fatal(err)
	}
	subjectID := sharingTestClassID
	durationHours := 24
	for _, settings := range []TeacherClassDocumentSharingSettings{
		{TargetStudents: false, TargetParents: false, DurationHours: &durationHours},
		{TargetStudents: true, DurationHours: intPointer(72)},
		{SubjectID: stringPointer("not-a-uuid"), TargetStudents: true, DurationHours: &durationHours},
		{
			TargetStudents: true, TargetStudentIDs: []string{"not-a-uuid"},
			DurationHours: &durationHours,
		},
		{
			TargetStudents: false, TargetStudentIDs: []string{sharingTestStudentID},
			DurationHours: &durationHours,
		},
	} {
		err := service.Save(
			context.Background(),
			authenticatedPrincipal(testUserID, domaine.RoleTeacher),
			sharingTestClassID,
			settings,
		)
		if !errors.Is(err, ErrInvalidDocumentSharingSettings) {
			t.Fatalf("préférences invalides acceptées: %+v, erreur=%v", settings, err)
		}
	}
	settings := TeacherClassDocumentSharingSettings{
		SubjectID: &subjectID, Message: "À lire avant le cours.",
		TargetStudents: true,
		TargetStudentIDs: []string{
			" " + sharingTestStudentID + " ",
			sharingTestStudentID,
		},
		DurationHours: intPointer(336),
	}
	if err := service.Save(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sharingTestClassID,
		settings,
	); err != nil {
		t.Fatalf("préférences valides refusées: %v", err)
	}
	if repository.saves != 1 || repository.settings.DurationHours == nil ||
		*repository.settings.DurationHours != 336 ||
		repository.settings.SubjectID == nil || *repository.settings.SubjectID != subjectID ||
		repository.settings.Message != "À lire avant le cours." ||
		len(repository.settings.TargetStudentIDs) != 1 ||
		repository.settings.TargetStudentIDs[0] != sharingTestStudentID {
		t.Fatalf("préférences non transmises: %+v", repository)
	}
	settings.DurationHours = nil
	if err := service.Save(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sharingTestClassID,
		settings,
	); err != nil {
		t.Fatalf("durée indéterminée refusée: %v", err)
	}
	if repository.settings.DurationHours != nil {
		t.Fatalf("durée indéterminée non transmise: %+v", repository.settings)
	}
}

func intPointer(value int) *int {
	return &value
}
