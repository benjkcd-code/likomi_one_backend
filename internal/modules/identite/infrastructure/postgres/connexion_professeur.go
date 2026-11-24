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

// ConsumeTeacherLoginCode consomme un code de reconnexion remis par l'admin.
// Il renvoie l'identifiant du professeur, ou ErrLoginCodeNotFound si le code
// est inconnu, déjà utilisé ou expiré.
func (r *Repository) ConsumeTeacherLoginCode(
	ctx context.Context,
	codeHash string,
) (string, error) {
	userID, err := r.queries.ConsumeTeacherLoginCode(ctx, codeHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", application.ErrLoginCodeNotFound
	}
	if err != nil {
		return "", fmt.Errorf("consommer le code de reconnexion: %w", err)
	}
	value, err := uuidString(userID)
	if err != nil {
		return "", fmt.Errorf("convertir l'identifiant du professeur: %w", err)
	}
	return value, nil
}

// FindLoginUserByID relit un compte complet après consommation d'un code.
func (r *Repository) FindLoginUserByID(
	ctx context.Context,
	userID string,
) (application.LoginUser, error) {
	id, err := uuidValue(userID)
	if err != nil {
		return application.LoginUser{}, err
	}
	row, err := r.queries.FindLoginUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.LoginUser{}, domaine.ErrUserNotFound
	}
	if err != nil {
		return application.LoginUser{}, fmt.Errorf("lire le compte de connexion: %w", err)
	}
	user, err := loginUserFromRow(row.ID, row.FirstName, row.LastName, row.Phone, row.Email, row.BirthDate, row.Roles)
	if err != nil {
		return application.LoginUser{}, err
	}
	if !contientRole(user.Roles, domaine.RoleTeacher.String()) {
		return user, nil
	}
	school, err := r.queries.GetLoginUserSchool(ctx, row.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return user, nil
	}
	if err != nil {
		return application.LoginUser{}, fmt.Errorf("lire l'établissement du professeur: %w", err)
	}
	schoolID, err := uuidString(school.ID)
	if err != nil {
		return application.LoginUser{}, fmt.Errorf("convertir l'identifiant de l'établissement: %w", err)
	}
	user.SchoolID = schoolID
	user.SchoolName = school.Name
	return user, nil
}

// CreateTeacherLoginCode enregistre un code de reconnexion remis par l'admin.
func (r *Repository) CreateTeacherLoginCode(
	ctx context.Context,
	userID string,
	codeHash string,
	expiresAt time.Time,
) error {
	id, err := uuidValue(userID)
	if err != nil {
		return err
	}
	err = r.queries.CreateTeacherLoginCode(ctx, genere.CreateTeacherLoginCodeParams{
		UserID:    id,
		CodeHash:  codeHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("enregistrer le code de reconnexion: %w", err)
	}
	return nil
}

func loginUserFromRow(
	id pgtype.UUID,
	firstName, lastName, phone, email, birthDate string,
	roles []string,
) (application.LoginUser, error) {
	value, err := uuidString(id)
	if err != nil {
		return application.LoginUser{}, fmt.Errorf("convertir l'identifiant du compte: %w", err)
	}
	return application.LoginUser{
		ID:        value,
		FirstName: firstName,
		LastName:  lastName,
		Phone:     phone,
		Email:     email,
		BirthDate: birthDate,
		Roles:     roles,
	}, nil
}

func contientRole(roles []string, role string) bool {
	for _, current := range roles {
		if current == role {
			return true
		}
	}
	return false
}
