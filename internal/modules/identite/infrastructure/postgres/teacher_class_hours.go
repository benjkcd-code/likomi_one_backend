package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

func (r *Repository) SetTeacherClassAnnualHours(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
	annualHours int,
) error {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return application.ErrTeacherCourseNotFound
	}

	affected, err := r.queries.SetTeacherClassAnnualHours(ctx, genere.SetTeacherClassAnnualHoursParams{
		AnnualHours: pgtype.Int4{
			Int32: int32(annualHours),
			Valid: true,
		},
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
	})
	if err != nil {
		return fmt.Errorf("enregistrer le volume horaire annuel: %w", err)
	}
	if affected == 0 {
		return application.ErrTeacherCourseNotFound
	}
	return nil
}

func (r *Repository) SetTeacherClassSubjectAnnualHours(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, subjectID string,
	annualHours int,
) error {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return application.ErrTeacherCourseNotFound
	}
	subjectUUID, err := uuidValue(subjectID)
	if err != nil {
		return application.ErrTeacherCourseNotFound
	}

	affected, err := r.queries.SetTeacherClassSubjectAnnualHours(
		ctx,
		genere.SetTeacherClassSubjectAnnualHoursParams{
			AnnualHours:   pgtype.Int4{Int32: int32(annualHours), Valid: true},
			SubjectID:     subjectUUID,
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("enregistrer les heures annuelles de la matière: %w", err)
	}
	if affected == 0 {
		return application.ErrTeacherCourseNotFound
	}
	return nil
}
