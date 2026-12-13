package application

import (
	"context"
	"errors"
	"strings"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var ErrInvalidDocumentSharingSettings = errors.New("les préférences de partage des documents sont invalides")

type TeacherClassDocumentSharingSettings struct {
	SubjectID        *string
	Message          string
	TargetStudents   bool
	TargetStudentIDs []string
	TargetParents    bool
	DurationHours    *int
}

type TeacherClassDocumentSharingSettingsRepository interface {
	ReadTeacherClassDocumentSharingSettings(
		context.Context,
		domaine.UserID,
		string,
	) (TeacherClassDocumentSharingSettings, error)
	SaveTeacherClassDocumentSharingSettings(
		context.Context,
		domaine.UserID,
		string,
		TeacherClassDocumentSharingSettings,
	) error
}

type TeacherClassDocumentSharingService struct {
	repository TeacherClassDocumentSharingSettingsRepository
}

func NewTeacherClassDocumentSharingService(
	repository TeacherClassDocumentSharingSettingsRepository,
) (*TeacherClassDocumentSharingService, error) {
	if repository == nil {
		return nil, errors.New("le repository des préférences de partage est requis")
	}
	return &TeacherClassDocumentSharingService{repository: repository}, nil
}

func (s *TeacherClassDocumentSharingService) Read(
	ctx context.Context,
	principal Principal,
	classID string,
) (TeacherClassDocumentSharingSettings, error) {
	if err := verifierProfesseur(principal); err != nil {
		return TeacherClassDocumentSharingSettings{}, err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return TeacherClassDocumentSharingSettings{}, ErrInvalidDocumentSharingSettings
	}
	return s.repository.ReadTeacherClassDocumentSharingSettings(ctx, principal.UserID(), classID)
}

func (s *TeacherClassDocumentSharingService) Save(
	ctx context.Context,
	principal Principal,
	classID string,
	settings TeacherClassDocumentSharingSettings,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return ErrInvalidDocumentSharingSettings
	}
	if settings.SubjectID != nil {
		subjectID := strings.TrimSpace(*settings.SubjectID)
		if !uuidPattern.MatchString(subjectID) {
			return ErrInvalidDocumentSharingSettings
		}
		settings.SubjectID = &subjectID
	}
	if !settings.TargetStudents && !settings.TargetParents {
		return ErrInvalidDocumentSharingSettings
	}
	studentIDs := make([]string, 0, len(settings.TargetStudentIDs))
	seenStudentIDs := make(map[string]struct{}, len(settings.TargetStudentIDs))
	for _, studentID := range settings.TargetStudentIDs {
		studentID = strings.ToLower(strings.TrimSpace(studentID))
		if !uuidPattern.MatchString(studentID) || !settings.TargetStudents {
			return ErrInvalidDocumentSharingSettings
		}
		if _, seen := seenStudentIDs[studentID]; seen {
			continue
		}
		seenStudentIDs[studentID] = struct{}{}
		studentIDs = append(studentIDs, studentID)
	}
	settings.TargetStudentIDs = studentIDs
	if settings.DurationHours != nil {
		switch *settings.DurationHours {
		case 24, 48, 168, 336:
		default:
			return ErrInvalidDocumentSharingSettings
		}
	}
	return s.repository.SaveTeacherClassDocumentSharingSettings(
		ctx,
		principal.UserID(),
		classID,
		settings,
	)
}
