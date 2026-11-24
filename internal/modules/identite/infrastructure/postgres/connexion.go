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

// FindLoginUser retrouve un compte par son numéro ou son mail, avec ses rôles
// et, pour un professeur, son premier établissement.
func (r *Repository) FindLoginUser(
	ctx context.Context,
	contact string,
) (application.LoginUser, error) {
	row, err := r.queries.FindLoginUserByContact(ctx, pgtype.Text{String: contact, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.LoginUser{}, domaine.ErrUserNotFound
	}
	if err != nil {
		return application.LoginUser{}, fmt.Errorf("lire le compte de connexion: %w", err)
	}
	id, err := uuidString(row.ID)
	if err != nil {
		return application.LoginUser{}, fmt.Errorf("convertir l'identifiant du compte: %w", err)
	}
	user := application.LoginUser{
		ID:        id,
		FirstName: row.FirstName,
		LastName:  row.LastName,
		Phone:     row.Phone,
		Email:     row.Email,
		BirthDate: row.BirthDate,
		Roles:     row.Roles,
	}

	estProfesseur := false
	for _, role := range row.Roles {
		if role == domaine.RoleTeacher.String() {
			estProfesseur = true
			break
		}
	}
	if !estProfesseur {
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

func (r *Repository) CreateLoginCode(
	ctx context.Context,
	code application.LoginCode,
) (string, error) {
	userID, err := uuidValue(code.UserID)
	if err != nil {
		return "", err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("démarrer la transaction du code de connexion: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", code.Contact); err != nil {
		return "", fmt.Errorf("verrouiller les demandes de code: %w", err)
	}
	var demandeRecente bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM login_codes
			WHERE contact = $1 AND created_at > now() - interval '1 minute'
		)
	`, code.Contact).Scan(&demandeRecente); err != nil {
		return "", fmt.Errorf("vérifier le délai entre demandes OTP: %w", err)
	}
	if demandeRecente {
		return "", application.ErrLoginCodeRateLimited
	}
	var demandesHeure int64
	if err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM login_codes
		WHERE contact = $1 AND created_at > now() - interval '1 hour'
	`, code.Contact).Scan(&demandesHeure); err != nil {
		return "", fmt.Errorf("compter les demandes OTP récentes: %w", err)
	}
	if demandesHeure >= 5 {
		return "", application.ErrLoginCodeRateLimited
	}
	if _, err := tx.Exec(ctx, `
		UPDATE login_codes
		SET consumed_at = now()
		WHERE contact = $1 AND consumed_at IS NULL
	`, code.Contact); err != nil {
		return "", fmt.Errorf("invalider les anciens codes OTP: %w", err)
	}
	id, err := genere.New(tx).CreateLoginCode(ctx, genere.CreateLoginCodeParams{
		UserID:    userID,
		Contact:   code.Contact,
		CodeHash:  code.CodeHash,
		ExpiresAt: pgtype.Timestamptz{Time: code.ExpiresAt, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("enregistrer le code de connexion: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("valider la demande OTP: %w", err)
	}
	codeID, err := uuidString(id)
	if err != nil {
		return "", fmt.Errorf("convertir l'identifiant du code: %w", err)
	}
	return codeID, nil
}

func (r *Repository) ActiveLoginCode(
	ctx context.Context,
	contact string,
) (application.LoginCode, error) {
	row, err := r.queries.GetActiveLoginCode(ctx, contact)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.LoginCode{}, nil
	}
	if err != nil {
		return application.LoginCode{}, fmt.Errorf("lire le code de connexion: %w", err)
	}
	id, err := uuidString(row.ID)
	if err != nil {
		return application.LoginCode{}, fmt.Errorf("convertir l'identifiant du code: %w", err)
	}
	userID, err := uuidString(row.UserID)
	if err != nil {
		return application.LoginCode{}, fmt.Errorf("convertir l'identifiant du compte: %w", err)
	}
	return application.LoginCode{
		ID:        id,
		UserID:    userID,
		Contact:   contact,
		CodeHash:  row.CodeHash,
		ExpiresAt: row.ExpiresAt.Time,
		Attempts:  int(row.FailedAttempts),
	}, nil
}

func (r *Repository) IncrementLoginCodeAttempts(
	ctx context.Context,
	codeID string,
	maxAttempts int,
) (bool, error) {
	id, err := uuidValue(codeID)
	if err != nil {
		return false, err
	}
	updated, err := r.queries.IncrementLoginCodeAttempts(ctx, genere.IncrementLoginCodeAttemptsParams{
		CodeID:      id,
		MaxAttempts: int32(maxAttempts),
	})
	if err != nil {
		return false, fmt.Errorf("compter l'essai du code: %w", err)
	}
	return updated == 1, nil
}

func (r *Repository) ConsumeLoginCode(ctx context.Context, codeID string) (bool, error) {
	id, err := uuidValue(codeID)
	if err != nil {
		return false, err
	}
	updated, err := r.queries.ConsumeLoginCode(ctx, id)
	if err != nil {
		return false, fmt.Errorf("consommer le code de connexion: %w", err)
	}
	return updated == 1, nil
}

func (r *Repository) CreateLoginSession(
	ctx context.Context,
	userID domaine.UserID,
	tokenHash string,
	expiresAt time.Time,
) (time.Time, error) {
	id, err := uuidValue(userID.String())
	if err != nil {
		return time.Time{}, err
	}
	row, err := r.queries.CreateLoginSession(ctx, genere.CreateLoginSessionParams{
		UserID:    id,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("créer la session de connexion: %w", err)
	}
	return row.ExpiresAt.Time, nil
}
