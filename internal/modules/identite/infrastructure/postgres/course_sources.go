package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

// tableAbsente reconnaît l'erreur PostgreSQL « undefined_table » (42P01). Les
// sources OCR sont une fonctionnalité additionnelle : tant que la migration
// n'est pas appliquée sur une base, la lecture et l'enregistrement des cours
// doivent continuer de fonctionner.
func tableAbsente(err error) bool {
	var erreurPostgres *pgconn.PgError
	return errors.As(err, &erreurPostgres) && erreurPostgres.Code == "42P01"
}

// CreateCourseSource enregistre le fichier original et la source en une transaction.
func (r *Repository) CreateCourseSource(
	ctx context.Context,
	ownerID domaine.UserID,
	input application.CourseSourceCreation,
) (application.CourseSource, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.CourseSource{}, err
	}
	var courseUUID pgtype.UUID
	if input.CourseID != "" {
		courseUUID, err = uuidValue(input.CourseID)
		if err != nil {
			return application.CourseSource{}, application.ErrSourceCoursInvalide
		}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.CourseSource{}, fmt.Errorf("ouvrir la transaction de la source: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	fileID, err := queries.CreateCourseSourceFile(ctx, genere.CreateCourseSourceFileParams{
		OwnerUserID:  ownerUUID,
		StorageKey:   input.Cle,
		OriginalName: input.FileName,
		MimeType:     input.MimeType,
		SizeBytes:    input.Size,
	})
	if err != nil {
		return application.CourseSource{}, fmt.Errorf("enregistrer le fichier de la source: %w", err)
	}
	row, err := queries.CreateCourseSource(ctx, genere.CreateCourseSourceParams{
		OwnerUserID: ownerUUID,
		CourseID:    courseUUID,
		FileID:      fileID,
		SourceType:  input.Type,
	})
	if err != nil {
		return application.CourseSource{}, fmt.Errorf("enregistrer la source du cours: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return application.CourseSource{}, fmt.Errorf("valider la source du cours: %w", err)
	}

	id, err := uuidString(row.ID)
	if err != nil {
		return application.CourseSource{}, fmt.Errorf("convertir l'identifiant de la source: %w", err)
	}
	return application.CourseSource{
		ID:         id,
		CourseID:   input.CourseID,
		SourceType: input.Type,
		Status:     "processing",
		FileName:   input.FileName,
		MimeType:   input.MimeType,
		SizeBytes:  input.Size,
		Pages:      []application.CourseSourcePage{},
		CreatedAt:  row.CreatedAt.Time,
	}, nil
}

// CourseOwnedByTeacher vérifie qu'un cours appartient au professeur.
func (r *Repository) CourseOwnedByTeacher(
	ctx context.Context,
	teacherID domaine.UserID,
	courseID string,
) (bool, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return false, err
	}
	courseUUID, err := uuidValue(courseID)
	if err != nil {
		return false, application.ErrSourceCoursCoursIntrouvable
	}
	owned, err := r.queries.CourseOwnedByTeacher(ctx, genere.CourseOwnedByTeacherParams{
		CourseID:      courseUUID,
		TeacherUserID: teacherUUID,
	})
	if err != nil {
		return false, fmt.Errorf("vérifier le cours du professeur: %w", err)
	}
	return owned, nil
}

// UpdateCourseSourceExtraction enregistre le résultat OCR d'une source.
func (r *Repository) UpdateCourseSourceExtraction(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID string,
	extraction application.CourseSourceExtraction,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.ErrSourceCoursIntrouvable
	}
	pages, err := json.Marshal(extraction.Pages)
	if err != nil {
		return fmt.Errorf("encoder les pages extraites: %w", err)
	}
	affected, err := r.queries.UpdateCourseSourceExtraction(
		ctx,
		genere.UpdateCourseSourceExtractionParams{
			PageCount:   int32(extraction.PageCount),
			OcrText:     extraction.Texte,
			OcrPages:    pages,
			OcrModel:    extraction.Modele,
			SourceID:    sourceUUID,
			OwnerUserID: ownerUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("enregistrer le résultat OCR: %w", err)
	}
	if affected == 0 {
		return application.ErrSourceCoursIntrouvable
	}
	return nil
}

// FailCourseSource marque la source en échec avec un code stable.
func (r *Repository) FailCourseSource(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID, code string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.ErrSourceCoursIntrouvable
	}
	if _, err := r.queries.FailCourseSource(ctx, genere.FailCourseSourceParams{
		FailureCode: code,
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	}); err != nil {
		return fmt.Errorf("marquer la source en échec: %w", err)
	}
	return nil
}

// ListCourseSources renvoie les sources du professeur, filtrables par cours.
func (r *Repository) ListCourseSources(
	ctx context.Context,
	ownerID domaine.UserID,
	courseID string,
) ([]application.CourseSource, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return nil, err
	}
	var courseUUID pgtype.UUID
	if courseID != "" {
		courseUUID, err = uuidValue(courseID)
		if err != nil {
			return nil, application.ErrSourceCoursInvalide
		}
	}
	rows, err := r.queries.ListCourseSources(ctx, genere.ListCourseSourcesParams{
		OwnerUserID: ownerUUID,
		CourseID:    courseUUID,
	})
	if err != nil {
		return nil, fmt.Errorf("lister les sources du professeur: %w", err)
	}
	sources := make([]application.CourseSource, 0, len(rows))
	for _, row := range rows {
		source, err := courseSourceFromRow(courseSourceRow{
			ID:           row.ID,
			CourseID:     row.CourseID,
			SourceType:   row.SourceType,
			Status:       row.Status,
			PageCount:    row.PageCount,
			OcrText:      row.OcrText,
			OcrPages:     row.OcrPages,
			OcrModel:     row.OcrModel,
			FailureCode:  row.FailureCode,
			ValidatedAt:  row.ValidatedAt,
			CreatedAt:    row.CreatedAt,
			OriginalName: row.OriginalName,
			MimeType:     row.MimeType,
			SizeBytes:    row.SizeBytes,
		})
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// GetCourseSource renvoie une source du professeur.
func (r *Repository) GetCourseSource(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID string,
) (application.CourseSource, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.CourseSource{}, err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.CourseSource{}, application.ErrSourceCoursIntrouvable
	}
	row, err := r.queries.GetCourseSource(ctx, genere.GetCourseSourceParams{
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.CourseSource{}, application.ErrSourceCoursIntrouvable
	}
	if err != nil {
		return application.CourseSource{}, fmt.Errorf("lire la source du cours: %w", err)
	}
	return courseSourceFromRow(courseSourceRow{
		ID:           row.ID,
		CourseID:     row.CourseID,
		SourceType:   row.SourceType,
		Status:       row.Status,
		PageCount:    row.PageCount,
		OcrText:      row.OcrText,
		OcrPages:     row.OcrPages,
		OcrModel:     row.OcrModel,
		FailureCode:  row.FailureCode,
		ValidatedAt:  row.ValidatedAt,
		CreatedAt:    row.CreatedAt,
		OriginalName: row.OriginalName,
		MimeType:     row.MimeType,
		SizeBytes:    row.SizeBytes,
	})
}

// UpdateCourseSourceText enregistre la correction du professeur.
func (r *Repository) UpdateCourseSourceText(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID, texte string,
	pages []application.CourseSourcePage,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.ErrSourceCoursIntrouvable
	}
	contenu, err := json.Marshal(pages)
	if err != nil {
		return fmt.Errorf("encoder les pages corrigées: %w", err)
	}
	affected, err := r.queries.UpdateCourseSourceText(ctx, genere.UpdateCourseSourceTextParams{
		OcrText:     texte,
		OcrPages:    contenu,
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return fmt.Errorf("enregistrer la correction de la source: %w", err)
	}
	if affected == 0 {
		return application.ErrSourceCoursIntrouvable
	}
	return nil
}

// ValidateCourseSource marque la source comme validée par le professeur.
func (r *Repository) ValidateCourseSource(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.ErrSourceCoursIntrouvable
	}
	affected, err := r.queries.ValidateCourseSource(ctx, genere.ValidateCourseSourceParams{
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return fmt.Errorf("valider la source du cours: %w", err)
	}
	if affected == 0 {
		return application.ErrSourceCoursInvalide
	}
	return nil
}

// AssociateCourseSource rattache ou détache une source d'un cours.
func (r *Repository) AssociateCourseSource(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID, courseID string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.ErrSourceCoursIntrouvable
	}
	var courseUUID pgtype.UUID
	if courseID != "" {
		courseUUID, err = uuidValue(courseID)
		if err != nil {
			return application.ErrSourceCoursInvalide
		}
	}
	affected, err := r.queries.AssociateCourseSource(ctx, genere.AssociateCourseSourceParams{
		CourseID:    courseUUID,
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return fmt.Errorf("associer la source au cours: %w", err)
	}
	if affected == 0 {
		return application.ErrSourceCoursIntrouvable
	}
	return nil
}

// DeleteCourseSource supprime la source, son fichier et renvoie la clé de stockage.
func (r *Repository) DeleteCourseSource(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID string,
) (string, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return "", err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return "", application.ErrSourceCoursIntrouvable
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("ouvrir la transaction de suppression: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	fileID, err := queries.DeleteCourseSource(ctx, genere.DeleteCourseSourceParams{
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", application.ErrSourceCoursIntrouvable
	}
	if err != nil {
		return "", fmt.Errorf("supprimer la source du cours: %w", err)
	}
	cle, err := queries.DeleteFileByID(ctx, fileID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("supprimer le fichier de la source: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("valider la suppression de la source: %w", err)
	}
	return cle, nil
}

// GetCourseSourceFile renvoie la référence du fichier original.
func (r *Repository) GetCourseSourceFile(
	ctx context.Context,
	ownerID domaine.UserID,
	sourceID string,
) (application.CourseSourceFile, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.CourseSourceFile{}, err
	}
	sourceUUID, err := uuidValue(sourceID)
	if err != nil {
		return application.CourseSourceFile{}, application.ErrSourceCoursIntrouvable
	}
	row, err := r.queries.GetCourseSourceFile(ctx, genere.GetCourseSourceFileParams{
		SourceID:    sourceUUID,
		OwnerUserID: ownerUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.CourseSourceFile{}, application.ErrSourceCoursIntrouvable
	}
	if err != nil {
		return application.CourseSourceFile{}, fmt.Errorf("lire le fichier de la source: %w", err)
	}
	return application.CourseSourceFile{
		Cle:      row.StorageKey,
		MimeType: row.MimeType,
		Nom:      row.OriginalName,
	}, nil
}

// replaceCourseSources détache puis rattache les sources validées d'un cours.
func replaceCourseSources(
	ctx context.Context,
	queries *genere.Queries,
	teacherUUID, courseUUID pgtype.UUID,
	sourceIDs []string,
) error {
	if err := queries.DetachCourseSources(ctx, genere.DetachCourseSourcesParams{
		CourseID:    courseUUID,
		OwnerUserID: teacherUUID,
	}); err != nil {
		// Sans la table des sources (migration non appliquée), il n'y a rien à
		// détacher : l'enregistrement du cours doit continuer de fonctionner.
		if tableAbsente(err) && len(sourceIDs) == 0 {
			return nil
		}
		return fmt.Errorf("détacher les sources du cours: %w", err)
	}
	for index, sourceID := range sourceIDs {
		sourceUUID, err := uuidValue(sourceID)
		if err != nil {
			return application.ErrSourceCoursInvalide
		}
		affected, err := queries.AttachCourseSource(ctx, genere.AttachCourseSourceParams{
			CourseID:    courseUUID,
			SortOrder:   int32(index),
			SourceID:    sourceUUID,
			OwnerUserID: teacherUUID,
		})
		if err != nil {
			return fmt.Errorf("rattacher la source au cours: %w", err)
		}
		if affected == 0 {
			return application.ErrSourceCoursInvalide
		}
	}
	return nil
}

type courseSourceRow struct {
	ID           pgtype.UUID
	CourseID     pgtype.UUID
	SourceType   string
	Status       string
	PageCount    int32
	OcrText      string
	OcrPages     []byte
	OcrModel     string
	FailureCode  string
	ValidatedAt  pgtype.Timestamptz
	CreatedAt    pgtype.Timestamptz
	OriginalName string
	MimeType     string
	SizeBytes    int64
}

func courseSourceFromRow(row courseSourceRow) (application.CourseSource, error) {
	id, err := uuidString(row.ID)
	if err != nil {
		return application.CourseSource{}, fmt.Errorf("convertir l'identifiant de la source: %w", err)
	}
	source := application.CourseSource{
		ID:          id,
		SourceType:  row.SourceType,
		Status:      row.Status,
		PageCount:   int(row.PageCount),
		Text:        row.OcrText,
		Model:       row.OcrModel,
		FailureCode: row.FailureCode,
		Validated:   row.ValidatedAt.Valid,
		FileName:    row.OriginalName,
		MimeType:    row.MimeType,
		SizeBytes:   row.SizeBytes,
		CreatedAt:   row.CreatedAt.Time,
		Pages:       []application.CourseSourcePage{},
	}
	if row.CourseID.Valid {
		courseID, err := uuidString(row.CourseID)
		if err != nil {
			return application.CourseSource{}, fmt.Errorf("convertir l'identifiant du cours: %w", err)
		}
		source.CourseID = courseID
	}
	if len(row.OcrPages) > 0 {
		var pages []application.CourseSourcePage
		if err := json.Unmarshal(row.OcrPages, &pages); err != nil {
			return application.CourseSource{}, fmt.Errorf("décoder les pages extraites: %w", err)
		}
		source.Pages = pages
	}
	return source, nil
}
