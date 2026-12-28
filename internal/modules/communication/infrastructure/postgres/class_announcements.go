package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amarie/likomi-one-backend/internal/modules/communication/application"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

var _ application.StudentClassAnnouncementsRepository = (*Repository)(nil)

type Repository struct {
	queries *genere.Queries
}

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, errors.New("le pool PostgreSQL est requis")
	}
	return &Repository{queries: genere.New(pool)}, nil
}

func (r *Repository) CountStudentUnreadClassAnnouncements(
	ctx context.Context,
	studentID string,
) (int64, error) {
	studentUUID, err := uuidValue(studentID)
	if err != nil {
		return 0, fmt.Errorf("convertir l'identifiant élève: %w", err)
	}
	count, err := r.queries.CountStudentUnreadClassAnnouncements(ctx, studentUUID)
	if err != nil {
		return 0, fmt.Errorf("compter les annonces non lues: %w", err)
	}
	return count, nil
}

func (r *Repository) MarkStudentClassAnnouncementRead(
	ctx context.Context,
	studentID, announcementID string,
) (bool, error) {
	studentUUID, err := uuidValue(studentID)
	if err != nil {
		return false, fmt.Errorf("convertir l'identifiant élève: %w", err)
	}
	announcementUUID, err := uuidValue(announcementID)
	if err != nil {
		return false, nil
	}
	_, err = r.queries.MarkStudentClassAnnouncementRead(
		ctx,
		genere.MarkStudentClassAnnouncementReadParams{
			AnnouncementID: announcementUUID,
			StudentUserID:  studentUUID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("enregistrer la lecture de l'annonce: %w", err)
	}
	return true, nil
}

func uuidValue(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		return pgtype.UUID{}, err
	}
	return id, nil
}
