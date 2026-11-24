package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

// AddClassSubject ajoute une matière à une classe que le professeur gère déjà.
func (r *Repository) AddClassSubject(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, subject string,
) (application.ClassSubjectResult, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.ClassSubjectResult{}, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return application.ClassSubjectResult{}, application.ErrTeacherCourseNotFound
	}

	classe, err := r.queries.GetClassContext(ctx, classUUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ClassSubjectResult{}, application.ErrTeacherCourseNotFound
	}
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("lire la classe: %w", err)
	}

	autorise, err := r.queries.TeacherCanManageClass(ctx, genere.TeacherCanManageClassParams{
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
	})
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("vérifier la classe du professeur: %w", err)
	}
	if !autorise {
		return application.ClassSubjectResult{}, application.ErrTeacherCourseClassNotAssigned
	}

	affectees, err := r.queries.InsertClassSubject(ctx, genere.InsertClassSubjectParams{
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
		Name:          subject,
	})
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("ajouter la matière: %w", err)
	}
	if affectees == 0 {
		return application.ClassSubjectResult{}, application.ErrClassSubjectExists
	}

	id, err := uuidString(classe.ID)
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
	}
	return application.ClassSubjectResult{
		ClassID:     id,
		Name:        classe.Name,
		Level:       classe.Level,
		SchoolName:  classe.SchoolName,
		SubjectName: subject,
		JoinCode:    classe.JoinCode,
	}, nil
}

// JoinClassByCode rattache un professeur à une classe existante par son code.
//
// Le code de classe est vérifié par son empreinte et doit être dans
// l'établissement du professeur. Si la classe a été créée avant le stockage du
// code en clair, un nouveau code est généré : sans cela, le professeur
// n'aurait aucun code à partager à ses élèves.
func (r *Repository) JoinClassByCode(
	ctx context.Context,
	teacherID domaine.UserID,
	joinCodeHash, subject string,
	regenerer func() (string, string, time.Time, error),
) (application.ClassSubjectResult, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.ClassSubjectResult{}, err
	}

	classe, err := r.queries.FindClassByJoinCodeHashForTeacher(ctx, joinCodeHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ClassSubjectResult{}, application.ErrClassJoinCodeUnknown
	}
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("chercher la classe par code: %w", err)
	}

	assigned, err := r.queries.TeacherAssignedToSchool(ctx, genere.TeacherAssignedToSchoolParams{
		TeacherUserID: teacherUUID,
		SchoolID:      classe.SchoolID,
	})
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("vérifier l'établissement du professeur: %w", err)
	}
	if !assigned {
		return application.ClassSubjectResult{}, application.ErrClassOutsideSchool
	}

	affectees, err := r.queries.InsertClassSubject(ctx, genere.InsertClassSubjectParams{
		ClassID:       classe.ID,
		TeacherUserID: teacherUUID,
		Name:          subject,
	})
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("ajouter la matière: %w", err)
	}
	if affectees == 0 {
		return application.ClassSubjectResult{}, application.ErrClassSubjectExists
	}

	code := classe.JoinCode
	if code == "" {
		clair, hash, expiration, err := regenerer()
		if err != nil {
			return application.ClassSubjectResult{}, fmt.Errorf("générer le code de classe: %w", err)
		}
		if _, err := r.queries.RegenerateTeacherClassJoinCode(
			ctx,
			genere.RegenerateTeacherClassJoinCodeParams{
				JoinCode:          pgtype.Text{String: clair, Valid: true},
				JoinCodeHash:      hash,
				JoinCodeExpiresAt: pgtype.Timestamptz{Time: expiration, Valid: true},
				ClassID:           classe.ID,
				TeacherUserID:     teacherUUID,
			},
		); err != nil {
			return application.ClassSubjectResult{}, fmt.Errorf("enregistrer le code de classe: %w", err)
		}
		code = clair
	}

	id, err := uuidString(classe.ID)
	if err != nil {
		return application.ClassSubjectResult{}, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
	}
	return application.ClassSubjectResult{
		ClassID:     id,
		Name:        classe.Name,
		Level:       classe.Level,
		SchoolName:  classe.SchoolName,
		SubjectName: subject,
		JoinCode:    code,
	}, nil
}
