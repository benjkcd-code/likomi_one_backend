package application

import (
	"context"
	"errors"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

// Erreurs de la gestion des matières d'une classe.
var (
	ErrClassSubjectExists   = errors.New("cette matière est déjà dans la classe")
	ErrClassOutsideSchool   = errors.New("cette classe n'est pas dans ton établissement")
	ErrClassJoinCodeUnknown = errors.New("ce code de classe n'existe pas ou a expiré")
)

const (
	maxClassSubjectName = 100
	minClassSubjectName = 2
)

// ClassSubjectResult décrit une matière ajoutée à une classe.
type ClassSubjectResult struct {
	ClassID     string
	Name        string
	Level       string
	SchoolName  string
	SubjectName string
	JoinCode    string
}

// ClassSubjectRepository porte l'ajout d'une matière et l'adhésion par code.
type ClassSubjectRepository interface {
	// AddClassSubject renvoie ErrTeacherCourseNotFound si la classe n'existe
	// pas, ErrTeacherCourseClassNotAssigned si le professeur n'y est pas
	// rattaché, et ErrClassSubjectExists si la matière est déjà présente.
	AddClassSubject(context.Context, domaine.UserID, string, string) (ClassSubjectResult, error)
	// JoinClassByCode renvoie ErrClassJoinCodeUnknown pour un code inconnu ou
	// expiré, ErrClassOutsideSchool hors établissement, et
	// ErrClassSubjectExists si le professeur enseigne déjà cette matière.
	JoinClassByCode(context.Context, domaine.UserID, string, string, func() (string, string, time.Time, error)) (ClassSubjectResult, error)
}

// AddClassSubject ajoute une matière à une classe existante.
type AddClassSubject struct {
	repository ClassSubjectRepository
}

func NewAddClassSubject(repository ClassSubjectRepository) (*AddClassSubject, error) {
	if repository == nil {
		return nil, errors.New("le repository des matières est requis")
	}
	return &AddClassSubject{repository: repository}, nil
}

func (uc *AddClassSubject) Execute(
	ctx context.Context,
	principal Principal,
	classID, subject string,
) (ClassSubjectResult, error) {
	if err := verifierProfesseur(principal); err != nil {
		return ClassSubjectResult{}, err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return ClassSubjectResult{}, ErrTeacherCourseNotFound
	}
	nom, err := normaliserMatiere(subject)
	if err != nil {
		return ClassSubjectResult{}, err
	}
	return uc.repository.AddClassSubject(ctx, principal.UserID(), classID, nom)
}

// JoinClassByCode rattache un professeur à une classe existante via son code.
//
// La classe garde son code : l'élève n'a rien à ressaisir, il voit simplement
// une matière de plus.
type JoinClassByCode struct {
	repository ClassSubjectRepository
	clock      func() time.Time
}

func NewJoinClassByCode(repository ClassSubjectRepository) (*JoinClassByCode, error) {
	if repository == nil {
		return nil, errors.New("le repository des matières est requis")
	}
	return &JoinClassByCode{repository: repository, clock: time.Now}, nil
}

func (uc *JoinClassByCode) Execute(
	ctx context.Context,
	principal Principal,
	code, subject string,
) (ClassSubjectResult, error) {
	if err := verifierProfesseur(principal); err != nil {
		return ClassSubjectResult{}, err
	}
	nom, err := normaliserMatiere(subject)
	if err != nil {
		return ClassSubjectResult{}, err
	}
	// Le code saisi est normalisé et haché comme à la création de la classe.
	codeHash, err := domaine.HashClassJoinCode(code)
	if err != nil {
		return ClassSubjectResult{}, ErrClassJoinCodeUnknown
	}
	return uc.repository.JoinClassByCode(
		ctx,
		principal.UserID(),
		codeHash,
		nom,
		func() (string, string, time.Time, error) {
			clair, hash, err := domaine.GenerateClassJoinCode()
			if err != nil {
				return "", "", time.Time{}, err
			}
			return clair, hash, uc.clock().UTC().Add(joinCodeValidity), nil
		},
	)
}

func normaliserMatiere(subject string) (string, error) {
	nom := strings.TrimSpace(subject)
	longueur := len([]rune(nom))
	if longueur < minClassSubjectName || longueur > maxClassSubjectName {
		return "", ErrInvalidTeacherCourse
	}
	return nom, nil
}
