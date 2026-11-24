package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidTeacherClass      = errors.New("les informations de la classe sont invalides")
	ErrInvalidTeacherClassHours = errors.New("le volume horaire annuel est invalide")
	ErrTeacherSchoolNotAssigned = errors.New("l'établissement n'est pas rattaché au professeur")
)

type TeacherClassInput struct {
	SchoolID string
	Name     string
	Level    string
	Subject  string
}

type TeacherClassRecord struct {
	ID          string
	Name        string
	Level       string
	SchoolName  string
	SubjectName string
}

type TeacherClassWriter interface {
	// CreateTeacherClass reçoit le code en clair et son empreinte : le code clair
	// est conservé pour pouvoir être réaffiché au professeur, l'empreinte seule
	// sert à vérifier un code saisi par un élève.
	CreateTeacherClass(
		context.Context,
		domaine.UserID,
		TeacherClassInput,
		string,
		string,
		time.Time,
	) (TeacherClassRecord, error)
}

type CreatedTeacherClass struct {
	TeacherClassRecord
	JoinCode string
}

type CreateTeacherClass struct {
	writer TeacherClassWriter
	clock  horloge.Horloge
}

func NewCreateTeacherClass(
	writer TeacherClassWriter,
	clock horloge.Horloge,
) (*CreateTeacherClass, error) {
	if writer == nil {
		return nil, errors.New("le créateur de classe professeur est requis")
	}
	if clock == nil {
		return nil, errors.New("l'horloge du créateur de classe professeur est requise")
	}
	return &CreateTeacherClass{writer: writer, clock: clock}, nil
}

func (uc *CreateTeacherClass) Execute(
	ctx context.Context,
	principal Principal,
	input TeacherClassInput,
) (CreatedTeacherClass, error) {
	if !principal.IsAuthenticated() {
		return CreatedTeacherClass{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return CreatedTeacherClass{}, ErrTeacherRoleRequired
	}

	input.SchoolID = strings.TrimSpace(input.SchoolID)
	input.Name = strings.TrimSpace(input.Name)
	input.Level = strings.TrimSpace(input.Level)
	input.Subject = strings.TrimSpace(input.Subject)
	if !uuidPattern.MatchString(input.SchoolID) ||
		!longueurValide(input.Name, 2, 80) ||
		!longueurValide(input.Level, 1, 40) ||
		!longueurValide(input.Subject, 2, 100) {
		return CreatedTeacherClass{}, ErrInvalidTeacherClass
	}

	joinCode, joinCodeHash, err := domaine.GenerateClassJoinCode()
	if err != nil {
		return CreatedTeacherClass{}, fmt.Errorf("générer le code de classe: %w", err)
	}
	record, err := uc.writer.CreateTeacherClass(
		ctx,
		principal.UserID(),
		input,
		joinCode,
		joinCodeHash,
		uc.clock.Maintenant().Add(90*24*time.Hour),
	)
	if err != nil {
		return CreatedTeacherClass{}, fmt.Errorf("créer la classe du professeur: %w", err)
	}
	if record.ID == "" || record.SchoolName == "" {
		return CreatedTeacherClass{}, errors.New("la classe créée contient des informations incomplètes")
	}
	return CreatedTeacherClass{TeacherClassRecord: record, JoinCode: joinCode}, nil
}
