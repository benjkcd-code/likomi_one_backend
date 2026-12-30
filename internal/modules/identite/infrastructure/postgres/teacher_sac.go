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
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

func (r *Repository) ListSacDocuments(
	ctx context.Context,
	ownerID domaine.UserID,
) ([]application.SacDocument, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListSacDocuments(ctx, ownerUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les documents du sac: %w", err)
	}
	documents := make([]application.SacDocument, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du document: %w", err)
		}
		documents = append(documents, application.SacDocument{
			ID:        id,
			Title:     row.Title,
			Kind:      row.Kind,
			Content:   row.Content,
			Summary:   row.Summary,
			ClassName: row.ClassName,
			FileName:  row.FileName,
			MimeType:  row.FileMimeType,
			SizeBytes: row.FileSizeBytes,
			Synced:    row.SyncedAt.Valid,
			CreatedAt: row.CreatedAt.Time,
		})
	}
	return documents, nil
}

func (r *Repository) CreateSacDocument(
	ctx context.Context,
	ownerID domaine.UserID,
	input application.SacDocumentInput,
	storageBucket string,
	storageKey string,
	hasFile bool,
) (application.SacDocument, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.SacDocument{}, err
	}
	var classUUID pgtype.UUID
	if input.ClassID != "" {
		classUUID, err = uuidValue(input.ClassID)
		if err != nil {
			return application.SacDocument{}, application.ErrInvalidSacDocument
		}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.SacDocument{}, fmt.Errorf("ouvrir la transaction du sac: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	var fileUUID pgtype.UUID
	if hasFile {
		fileUUID, err = queries.CreateSacFile(ctx, genere.CreateSacFileParams{
			OwnerUserID:   ownerUUID,
			StorageBucket: storageBucket,
			StorageKey:    storageKey,
			OriginalName:  input.FileName,
			MimeType:      input.MimeType,
			SizeBytes:     input.Size,
		})
		if err != nil {
			return application.SacDocument{}, fmt.Errorf("enregistrer le fichier du sac: %w", err)
		}
	}

	syncedAt := pgtype.Timestamptz{}
	if hasFile {
		syncedAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	}
	row, err := queries.CreateSacDocument(ctx, genere.CreateSacDocumentParams{
		OwnerUserID: ownerUUID,
		ClassID:     classUUID,
		Title:       input.Title,
		Kind:        input.Kind,
		Content:     input.Content,
		Summary:     input.Summary,
		FileID:      fileUUID,
		SyncedAt:    syncedAt,
	})
	if err != nil {
		return application.SacDocument{}, fmt.Errorf("enregistrer le document du sac: %w", err)
	}
	if classUUID.Valid {
		if err := touchClassFeedVersionTx(
			ctx,
			tx,
			classUUID,
			application.FeedScopeDocuments,
		); err != nil {
			return application.SacDocument{}, fmt.Errorf("incrémenter la révision des documents: %w", err)
		}
		if err := addClassFeedAlertTx(
			ctx,
			tx,
			classUUID,
			row.ID,
			"document",
			"Un nouveau document est disponible : "+input.Title+".",
			nil,
		); err != nil {
			return application.SacDocument{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return application.SacDocument{}, fmt.Errorf("valider le document du sac: %w", err)
	}

	id, err := uuidString(row.ID)
	if err != nil {
		return application.SacDocument{}, fmt.Errorf("convertir l'identifiant du document: %w", err)
	}
	return application.SacDocument{
		ID:        id,
		Title:     input.Title,
		Kind:      input.Kind,
		Content:   input.Content,
		Summary:   input.Summary,
		FileName:  input.FileName,
		MimeType:  input.MimeType,
		SizeBytes: input.Size,
		Synced:    hasFile,
		CreatedAt: row.CreatedAt.Time,
	}, nil
}

func (r *Repository) UpdateSacDocumentText(
	ctx context.Context,
	ownerID domaine.UserID,
	documentID, content, summary string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	documentUUID, err := uuidValue(documentID)
	if err != nil {
		return application.ErrSacDocumentNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction de modification du document: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	updated, err := queries.UpdateSacDocumentText(ctx, genere.UpdateSacDocumentTextParams{
		Content:     content,
		Summary:     summary,
		DocumentID:  documentUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return fmt.Errorf("mettre à jour le document du sac: %w", err)
	}
	if updated == 0 {
		return application.ErrSacDocumentNotFound
	}
	if err := touchSacDocumentClassesTx(ctx, tx, documentUUID); err != nil {
		return fmt.Errorf("incrémenter la révision des documents: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider la modification du document: %w", err)
	}
	return nil
}

func (r *Repository) DeleteSacDocument(
	ctx context.Context,
	ownerID domaine.UserID,
	documentID string,
) (application.SacFileReference, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.SacFileReference{}, err
	}
	documentUUID, err := uuidValue(documentID)
	if err != nil {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}

	row, err := r.queries.GetSacDocument(ctx, genere.GetSacDocumentParams{
		DocumentID:  documentUUID,
		OwnerUserID: ownerUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	if err != nil {
		return application.SacFileReference{}, fmt.Errorf("lire le document à supprimer: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.SacFileReference{}, fmt.Errorf("ouvrir la transaction du sac: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	if err := addSacDocumentTombstonesTx(ctx, tx, documentUUID); err != nil {
		return application.SacFileReference{}, fmt.Errorf("enregistrer la suppression du document: %w", err)
	}
	deleted, err := queries.DeleteSacDocument(ctx, genere.DeleteSacDocumentParams{
		DocumentID:  documentUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return application.SacFileReference{}, fmt.Errorf("supprimer le document du sac: %w", err)
	}
	if deleted == 0 {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	if row.FileID.Valid {
		if err := queries.DeleteSacFile(ctx, row.FileID); err != nil {
			return application.SacFileReference{}, fmt.Errorf("supprimer le fichier du sac: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return application.SacFileReference{}, fmt.Errorf("valider la suppression du document: %w", err)
	}
	return application.SacFileReference{
		Bucket: row.StorageBucket,
		Key:    row.StorageKey,
	}, nil
}

func (r *Repository) MarkSacDocumentsSynced(
	ctx context.Context,
	ownerID domaine.UserID,
) (int64, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return 0, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("ouvrir la transaction de synchronisation des documents: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	classIDs, err := listUnsyncedSacDocumentClassesTx(ctx, tx, ownerUUID)
	if err != nil {
		return 0, fmt.Errorf("lire les classes des documents en attente: %w", err)
	}
	count, err := r.queries.WithTx(tx).MarkSacDocumentsSynced(ctx, ownerUUID)
	if err != nil {
		return 0, fmt.Errorf("marquer les documents du sac en ligne: %w", err)
	}
	if count > 0 {
		for _, classID := range classIDs {
			if err := touchClassFeedVersionTx(
				ctx,
				tx,
				classID,
				application.FeedScopeDocuments,
			); err != nil {
				return 0, fmt.Errorf("incrémenter la révision des documents synchronisés: %w", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("valider la synchronisation des documents: %w", err)
	}
	return count, nil
}

func (r *Repository) GetSacDocumentFile(
	ctx context.Context,
	ownerID domaine.UserID,
	documentID string,
) (application.SacFileReference, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.SacFileReference{}, err
	}
	documentUUID, err := uuidValue(documentID)
	if err != nil {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	row, err := r.queries.GetSacDocument(ctx, genere.GetSacDocumentParams{
		DocumentID:  documentUUID,
		OwnerUserID: ownerUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	if err != nil {
		return application.SacFileReference{}, fmt.Errorf("lire le fichier du document: %w", err)
	}
	return application.SacFileReference{
		Bucket: row.StorageBucket,
		Key:    row.StorageKey,
	}, nil
}

func (r *Repository) GetStudentChapterDocumentFile(
	ctx context.Context,
	studentID domaine.UserID,
	chapterID string,
	documentID string,
) (application.SacFileReference, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.SacFileReference{}, err
	}
	chapterUUID, err := uuidValue(chapterID)
	if err != nil {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	documentUUID, err := uuidValue(documentID)
	if err != nil {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	row, err := r.queries.GetStudentChapterDocumentFile(
		ctx,
		genere.GetStudentChapterDocumentFileParams{
			StudentUserID: studentUUID,
			ChapterID:     chapterUUID,
			DocumentID:    documentUUID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	if err != nil {
		return application.SacFileReference{}, fmt.Errorf("lire le fichier du chapitre élève: %w", err)
	}
	return application.SacFileReference{
		Bucket: row.StorageBucket,
		Key:    row.StorageKey,
	}, nil
}

func (r *Repository) ListStudentClassDocuments(
	ctx context.Context,
	studentID domaine.UserID,
	subjectID string,
) ([]application.StudentClassDocument, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	subjectUUID, err := uuidValue(subjectID)
	if err != nil {
		return nil, application.ErrSacDocumentNotFound
	}
	rows, err := r.queries.ListStudentClassDocuments(
		ctx,
		genere.ListStudentClassDocumentsParams{
			StudentUserID: studentUUID,
			SubjectID:     subjectUUID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("lire les documents partagés avec l'élève: %w", err)
	}
	documents := make([]application.StudentClassDocument, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du document partagé: %w", err)
		}
		documents = append(documents, application.StudentClassDocument{
			ID:        id,
			Title:     row.Title,
			Content:   row.Content,
			Summary:   row.Summary,
			FileName:  row.FileName,
			MimeType:  row.FileMimeType,
			SizeBytes: row.FileSizeBytes,
		})
	}
	return documents, nil
}

func (r *Repository) GetStudentClassDocumentFile(
	ctx context.Context,
	studentID domaine.UserID,
	subjectID string,
	documentID string,
) (application.SacFileReference, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.SacFileReference{}, err
	}
	subjectUUID, err := uuidValue(subjectID)
	if err != nil {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	documentUUID, err := uuidValue(documentID)
	if err != nil {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	row, err := r.queries.GetStudentClassDocumentFile(
		ctx,
		genere.GetStudentClassDocumentFileParams{
			StudentUserID: studentUUID,
			SubjectID:     subjectUUID,
			DocumentID:    documentUUID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.SacFileReference{}, application.ErrSacDocumentNotFound
	}
	if err != nil {
		return application.SacFileReference{}, fmt.Errorf("lire le fichier du document partagé: %w", err)
	}
	return application.SacFileReference{
		Bucket: row.StorageBucket,
		Key:    row.StorageKey,
	}, nil
}

func (r *Repository) ListSacPlaylists(
	ctx context.Context,
	ownerID domaine.UserID,
) ([]application.SacPlaylist, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListSacPlaylists(ctx, ownerUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les playlists du sac: %w", err)
	}
	links, err := r.queries.ListSacPlaylistDocuments(ctx, ownerUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les documents des playlists: %w", err)
	}

	documents := make(map[pgtype.UUID][]string, len(rows))
	for _, link := range links {
		documentID, err := uuidString(link.DocumentID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du document de playlist: %w", err)
		}
		documents[link.PlaylistID] = append(documents[link.PlaylistID], documentID)
	}

	playlists := make([]application.SacPlaylist, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de playlist: %w", err)
		}
		ids := documents[row.ID]
		if ids == nil {
			ids = []string{}
		}
		playlists = append(playlists, application.SacPlaylist{
			ID:          id,
			Name:        row.Name,
			DocumentIDs: ids,
		})
	}
	return playlists, nil
}

func (r *Repository) CreateSacPlaylist(
	ctx context.Context,
	ownerID domaine.UserID,
	name string,
) (application.SacPlaylist, error) {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return application.SacPlaylist{}, err
	}
	row, err := r.queries.CreateSacPlaylist(ctx, genere.CreateSacPlaylistParams{
		OwnerUserID: ownerUUID,
		Name:        name,
	})
	if uniqueViolation(err) {
		return application.SacPlaylist{}, application.ErrSacPlaylistExists
	}
	if err != nil {
		return application.SacPlaylist{}, fmt.Errorf("créer la playlist du sac: %w", err)
	}
	id, err := uuidString(row.ID)
	if err != nil {
		return application.SacPlaylist{}, fmt.Errorf("convertir l'identifiant de playlist: %w", err)
	}
	return application.SacPlaylist{ID: id, Name: row.Name, DocumentIDs: []string{}}, nil
}

func (r *Repository) RenameSacPlaylist(
	ctx context.Context,
	ownerID domaine.UserID,
	playlistID, name string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	playlistUUID, err := uuidValue(playlistID)
	if err != nil {
		return application.ErrSacPlaylistNotFound
	}
	updated, err := r.queries.RenameSacPlaylist(ctx, genere.RenameSacPlaylistParams{
		Name:        name,
		PlaylistID:  playlistUUID,
		OwnerUserID: ownerUUID,
	})
	if uniqueViolation(err) {
		return application.ErrSacPlaylistExists
	}
	if err != nil {
		return fmt.Errorf("renommer la playlist du sac: %w", err)
	}
	if updated == 0 {
		return application.ErrSacPlaylistNotFound
	}
	return nil
}

func (r *Repository) DeleteSacPlaylist(
	ctx context.Context,
	ownerID domaine.UserID,
	playlistID string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	playlistUUID, err := uuidValue(playlistID)
	if err != nil {
		return application.ErrSacPlaylistNotFound
	}
	deleted, err := r.queries.DeleteSacPlaylist(ctx, genere.DeleteSacPlaylistParams{
		PlaylistID:  playlistUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return fmt.Errorf("supprimer la playlist du sac: %w", err)
	}
	if deleted == 0 {
		return application.ErrSacPlaylistNotFound
	}
	return nil
}

func (r *Repository) ReplaceSacPlaylistDocuments(
	ctx context.Context,
	ownerID domaine.UserID,
	playlistID string,
	documentIDs []string,
) error {
	ownerUUID, err := uuidValue(ownerID.String())
	if err != nil {
		return err
	}
	playlistUUID, err := uuidValue(playlistID)
	if err != nil {
		return application.ErrSacPlaylistNotFound
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction de la playlist: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	owned, err := queries.SacPlaylistOwned(ctx, genere.SacPlaylistOwnedParams{
		PlaylistID:  playlistUUID,
		OwnerUserID: ownerUUID,
	})
	if err != nil {
		return fmt.Errorf("vérifier la playlist du sac: %w", err)
	}
	if !owned {
		return application.ErrSacPlaylistNotFound
	}
	if err := queries.DeleteSacPlaylistDocuments(ctx, playlistUUID); err != nil {
		return fmt.Errorf("remplacer les documents de la playlist: %w", err)
	}
	for index, documentID := range documentIDs {
		documentUUID, err := uuidValue(documentID)
		if err != nil {
			return application.ErrInvalidSacPlaylist
		}
		if err := queries.AddSacPlaylistDocument(ctx, genere.AddSacPlaylistDocumentParams{
			PlaylistID:  playlistUUID,
			DocumentID:  documentUUID,
			SortOrder:   int32(index),
			OwnerUserID: ownerUUID,
		}); err != nil {
			return fmt.Errorf("ajouter un document à la playlist: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider la playlist du sac: %w", err)
	}
	return nil
}

func uniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
