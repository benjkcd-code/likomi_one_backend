package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

// ListSchools renvoie les établissements disponibles pour l'interface admin.
func (r *Repository) ListSchools(ctx context.Context) ([]application.AdminSchool, error) {
	rows, err := r.queries.ListSchools(ctx)
	if err != nil {
		return nil, fmt.Errorf("lister les établissements: %w", err)
	}
	schools := make([]application.AdminSchool, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de l'établissement: %w", err)
		}
		schools = append(schools, application.AdminSchool{ID: id, Name: row.Name})
	}
	return schools, nil
}

// FindSchool relit un établissement par son identifiant.
func (r *Repository) FindSchool(ctx context.Context, id string) (application.AdminSchool, error) {
	schoolID, err := uuidValue(id)
	if err != nil {
		return application.AdminSchool{}, application.ErrAdminSchoolNotFound
	}
	row, err := r.queries.GetSchool(ctx, schoolID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AdminSchool{}, application.ErrAdminSchoolNotFound
	}
	if err != nil {
		return application.AdminSchool{}, fmt.Errorf("lire l'établissement: %w", err)
	}
	value, err := uuidString(row.ID)
	if err != nil {
		return application.AdminSchool{}, fmt.Errorf("convertir l'identifiant de l'établissement: %w", err)
	}
	return application.AdminSchool{ID: value, Name: row.Name}, nil
}

// ListTeachers renvoie les comptes ayant le rôle professeur.
func (r *Repository) ListTeachers(ctx context.Context) ([]application.AdminTeacher, error) {
	rows, err := r.queries.ListAdminTeachers(ctx)
	if err != nil {
		return nil, fmt.Errorf("lister les professeurs: %w", err)
	}
	teachers := make([]application.AdminTeacher, 0, len(rows))
	for _, row := range rows {
		value, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du professeur: %w", err)
		}
		teachers = append(teachers, application.AdminTeacher{
			ID:        value,
			FirstName: row.FirstName,
			LastName:  row.LastName,
			Phone:     row.Phone,
			Email:     row.Email,
			CreatedAt: row.CreatedAt.Time,
		})
	}
	return teachers, nil
}

// CreateTeacherRegistrationCode enregistre un code d'inscription admin.
func (r *Repository) CreateTeacherRegistrationCode(
	ctx context.Context,
	codeHash string,
	schoolID string,
	expiresAt time.Time,
) error {
	schoolUUID, err := uuidValue(schoolID)
	if err != nil {
		return application.ErrAdminSchoolNotFound
	}
	err = r.queries.CreateAdminTeacherRegistrationCode(ctx, genere.CreateAdminTeacherRegistrationCodeParams{
		CodeHash:  codeHash,
		SchoolID:  schoolUUID,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		if pgErr := new(pgconn.PgError); errors.As(err, &pgErr) &&
			pgErr.Code == "23503" &&
			pgErr.ConstraintName == "teacher_registration_codes_school_id_fkey" {
			return application.ErrAdminSchoolNotFound
		}
		return fmt.Errorf("enregistrer le code d'inscription: %w", err)
	}
	return nil
}
