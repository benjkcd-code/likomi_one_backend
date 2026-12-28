package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

// Erreurs du rattachement d'un élève à une classe.
var (
	ErrJoinTokenInvalid    = errors.New("le jeton de rattachement est invalide ou expiré")
	ErrClassCodeInvalid    = errors.New("le code de classe est invalide")
	ErrClassCodeExpired    = errors.New("le code de classe a expiré")
	ErrClassClosed         = errors.New("la classe n'accepte plus de demande")
	ErrClassFull           = errors.New("la classe est complète")
	ErrJoinDecisionInvalid = errors.New("la décision est invalide")
	ErrJoinRequestNotFound = errors.New("la demande de rattachement est introuvable")
)

// Statuts d'une demande de rattachement.
const (
	ClassMembershipPending = "pending"
	ClassMembershipActive  = "active"
	ClassMembershipRefused = "refused"
)

// studentSessionLifetime borne la durée de vie de la session élève émise au
// rattachement, alignée sur celle des autres sessions.
const studentSessionLifetime = 7 * 24 * time.Hour

// ClassSummary décrit la classe rejointe, sans exposer son code.
type ClassSummary struct {
	ID         string
	Name       string
	Level      string
	SchoolName string
}

// ClassJoinResult est le résultat d'une demande de rattachement.
type ClassJoinResult struct {
	// Status vaut pending jusqu'à l'approbation du professeur.
	Status string
	Class  ClassSummary

	// AccessToken ouvre une session élève. Les données de classe restent
	// inaccessibles tant que l'adhésion est pending.
	AccessToken string
	ExpiresAt   time.Time
}

// ClassJoinOutcome est le résultat brut renvoyé par l'adaptateur.
type ClassJoinOutcome struct {
	Status     string
	ClassID    string
	ClassName  string
	ClassLevel string
	SchoolName string
}

// ClassJoinRequest est une demande en attente de décision.
type ClassJoinRequest struct {
	StudentID   string
	FirstName   string
	LastName    string
	RequestedAt time.Time
}

type StudentClassMembership struct {
	ClassID     string
	Status      string
	RequestedAt time.Time
}

// ClassJoinRepository porte le rattachement et la validation des demandes.
type ClassJoinRepository interface {
	// JoinClassWithToken consomme le jeton de rattachement, crée ou réactive
	// l'adhésion, puis ouvre la session élève dans la même transaction : un
	// échec laisse le jeton utilisable pour réessayer.
	JoinClassWithToken(
		context.Context,
		string,
		string,
		string,
		time.Time,
	) (ClassJoinOutcome, error)
	JoinClassWithSession(context.Context, domaine.UserID, string) (ClassJoinOutcome, error)
	ListStudentClassMemberships(context.Context, domaine.UserID) ([]StudentClassMembership, error)
	ListClassJoinRequests(context.Context, domaine.UserID, string) ([]ClassJoinRequest, error)
	DecideClassJoinRequest(context.Context, domaine.UserID, string, string, string) error
}

type ClassJoinRealtimeBroadcaster interface {
	PublishClassJoinAccepted(context.Context, string) error
	PublishClassJoinRequested(context.Context, string) error
}

// JoinClass rattache l'élève à une classe à partir de son code.
type JoinClass struct {
	repository  ClassJoinRepository
	broadcaster ClassJoinRealtimeBroadcaster
}

func NewJoinClass(
	repository ClassJoinRepository,
	broadcasters ...ClassJoinRealtimeBroadcaster,
) (*JoinClass, error) {
	if repository == nil {
		return nil, errors.New("le repository du rattachement est requis")
	}
	if len(broadcasters) > 1 {
		return nil, errors.New("un seul diffuseur Realtime peut être configuré")
	}
	var broadcaster ClassJoinRealtimeBroadcaster
	if len(broadcasters) == 1 {
		broadcaster = broadcasters[0]
	}
	return &JoinClass{
		repository:  repository,
		broadcaster: broadcaster,
	}, nil
}

func (uc *JoinClass) Execute(ctx context.Context, joinToken, classCode string) (ClassJoinResult, error) {
	joinToken = strings.TrimSpace(joinToken)
	if joinToken == "" {
		return ClassJoinResult{}, ErrJoinTokenInvalid
	}
	tokenHash, err := domaine.HashJoinToken(joinToken)
	if err != nil {
		return ClassJoinResult{}, ErrJoinTokenInvalid
	}

	codeHash, err := domaine.HashClassJoinCode(classCode)
	if err != nil {
		return ClassJoinResult{}, ErrClassCodeInvalid
	}

	accessToken, sessionTokenHash, err := newSessionToken()
	if err != nil {
		return ClassJoinResult{}, fmt.Errorf("générer le jeton de session: %w", err)
	}
	sessionExpiresAt := time.Now().UTC().Add(studentSessionLifetime)

	outcome, err := uc.repository.JoinClassWithToken(
		ctx,
		tokenHash,
		codeHash,
		sessionTokenHash,
		sessionExpiresAt,
	)
	if err != nil {
		return ClassJoinResult{}, err
	}
	result := ClassJoinResult{
		Status: outcome.Status,
		Class: ClassSummary{
			ID:         outcome.ClassID,
			Name:       outcome.ClassName,
			Level:      outcome.ClassLevel,
			SchoolName: outcome.SchoolName,
		},
		AccessToken: accessToken,
		ExpiresAt:   sessionExpiresAt,
	}
	if outcome.Status == ClassMembershipPending && uc.broadcaster != nil {
		if err := uc.broadcaster.PublishClassJoinRequested(ctx, outcome.ClassID); err != nil {
			return ClassJoinResult{}, fmt.Errorf(
				"diffuser la demande Realtime: %w",
				err,
			)
		}
	}
	return result, nil
}

// ExecuteForStudent rattache une session élève déjà authentifiée sans consommer
// de jeton de rattachement ni ouvrir une seconde session.
func (uc *JoinClass) ExecuteForStudent(
	ctx context.Context,
	principal Principal,
	classCode string,
) (ClassJoinResult, error) {
	if !principal.IsAuthenticated() {
		return ClassJoinResult{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return ClassJoinResult{}, ErrStudentRoleRequired
	}
	codeHash, err := domaine.HashClassJoinCode(strings.TrimSpace(classCode))
	if err != nil {
		return ClassJoinResult{}, ErrClassCodeInvalid
	}
	outcome, err := uc.repository.JoinClassWithSession(ctx, principal.UserID(), codeHash)
	if err != nil {
		return ClassJoinResult{}, err
	}
	result := ClassJoinResult{
		Status: outcome.Status,
		Class: ClassSummary{
			ID:         outcome.ClassID,
			Name:       outcome.ClassName,
			Level:      outcome.ClassLevel,
			SchoolName: outcome.SchoolName,
		},
	}
	if outcome.Status == ClassMembershipPending && uc.broadcaster != nil {
		if err := uc.broadcaster.PublishClassJoinRequested(ctx, outcome.ClassID); err != nil {
			return ClassJoinResult{}, fmt.Errorf(
				"diffuser la demande Realtime: %w",
				err,
			)
		}
	}
	return result, nil
}

type ListStudentClassMemberships struct {
	repository ClassJoinRepository
}

func NewListStudentClassMemberships(
	repository ClassJoinRepository,
) (*ListStudentClassMemberships, error) {
	if repository == nil {
		return nil, errors.New("le repository des adhésions élève est requis")
	}
	return &ListStudentClassMemberships{repository: repository}, nil
}

func (uc *ListStudentClassMemberships) Execute(
	ctx context.Context,
	principal Principal,
) ([]StudentClassMembership, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return nil, ErrStudentRoleRequired
	}
	memberships, err := uc.repository.ListStudentClassMemberships(ctx, principal.UserID())
	if err != nil {
		return nil, err
	}
	if memberships == nil {
		memberships = []StudentClassMembership{}
	}
	return memberships, nil
}

// ListClassJoinRequests liste les demandes en attente d'une classe du professeur.
type ListClassJoinRequests struct {
	repository ClassJoinRepository
}

func NewListClassJoinRequests(repository ClassJoinRepository) (*ListClassJoinRequests, error) {
	if repository == nil {
		return nil, errors.New("le repository du rattachement est requis")
	}
	return &ListClassJoinRequests{repository: repository}, nil
}

func (uc *ListClassJoinRequests) Execute(
	ctx context.Context,
	principal Principal,
	classID string,
) ([]ClassJoinRequest, error) {
	if err := verifierProfesseur(principal); err != nil {
		return nil, err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return nil, ErrTeacherCourseNotFound
	}
	requests, err := uc.repository.ListClassJoinRequests(ctx, principal.UserID(), classID)
	if err != nil {
		return nil, err
	}
	if requests == nil {
		requests = []ClassJoinRequest{}
	}
	return requests, nil
}

// DecideClassJoinRequest accepte ou refuse une demande en attente.
type DecideClassJoinRequest struct {
	repository  ClassJoinRepository
	broadcaster ClassJoinRealtimeBroadcaster
}

func NewDecideClassJoinRequest(
	repository ClassJoinRepository,
	broadcasters ...ClassJoinRealtimeBroadcaster,
) (*DecideClassJoinRequest, error) {
	if repository == nil {
		return nil, errors.New("le repository du rattachement est requis")
	}
	if len(broadcasters) > 1 {
		return nil, errors.New("un seul diffuseur Realtime peut être configuré")
	}
	var broadcaster ClassJoinRealtimeBroadcaster
	if len(broadcasters) == 1 {
		broadcaster = broadcasters[0]
	}
	return &DecideClassJoinRequest{
		repository:  repository,
		broadcaster: broadcaster,
	}, nil
}

func (uc *DecideClassJoinRequest) Execute(
	ctx context.Context,
	principal Principal,
	classID, studentID, decision string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	classID = strings.TrimSpace(classID)
	studentID = strings.TrimSpace(studentID)
	if !uuidPattern.MatchString(classID) || !uuidPattern.MatchString(studentID) {
		return ErrTeacherCourseNotFound
	}
	decision = strings.ToLower(strings.TrimSpace(decision))
	switch decision {
	case ClassMembershipActive, ClassMembershipRefused:
	default:
		return ErrJoinDecisionInvalid
	}
	if err := uc.repository.DecideClassJoinRequest(
		ctx,
		principal.UserID(),
		classID,
		studentID,
		decision,
	); err != nil {
		return err
	}
	if decision == ClassMembershipActive && uc.broadcaster != nil {
		if err := uc.broadcaster.PublishClassJoinAccepted(ctx, studentID); err != nil {
			return fmt.Errorf("diffuser l’acceptation Realtime: %w", err)
		}
	}
	return nil
}
