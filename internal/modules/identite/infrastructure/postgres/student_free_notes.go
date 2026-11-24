package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

var _ application.StudentFreeNoteRepository = (*Repository)(nil)

func (r *Repository) ListStudentFreeNotes(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.StudentFreeNote, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListStudentFreeNotes(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les notes libres de l'élève: %w", err)
	}
	notes := make([]application.StudentFreeNote, 0, len(rows))
	for _, row := range rows {
		note, err := studentFreeNoteFromListRow(row)
		if err != nil {
			return nil, fmt.Errorf("convertir une note libre: %w", err)
		}
		notes = append(notes, note)
	}
	return notes, nil
}

func (r *Repository) CreateStudentFreeNote(
	ctx context.Context,
	studentID domaine.UserID,
	input application.StudentFreeNoteInput,
) (application.StudentFreeNote, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	subjectUUID, chapterUUID, lessonUUID, err := studentFreeNoteTargetUUIDs(input)
	if err != nil {
		return application.StudentFreeNote{}, application.ErrInvalidStudentFreeNote
	}
	boldRanges, err := json.Marshal(input.BoldRanges)
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("encoder les plages en gras de la note: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("ouvrir la transaction de création de note: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := validateStudentFreeNoteTargets(
		ctx, queries, studentUUID, subjectUUID, chapterUUID, lessonUUID,
	); err != nil {
		return application.StudentFreeNote{}, err
	}
	id, err := queries.CreateStudentFreeNote(ctx, genere.CreateStudentFreeNoteParams{
		StudentUserID:  studentUUID,
		Content:        input.Content,
		ClassSubjectID: subjectUUID,
		ChapterID:      chapterUUID,
		LessonID:       lessonUUID,
		BoldRanges:     boldRanges,
	})
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("créer la note libre: %w", err)
	}
	note, err := readStudentFreeNote(ctx, queries, studentUUID, id)
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("valider la création de note: %w", err)
	}
	return note, nil
}

func (r *Repository) UpdateStudentFreeNote(
	ctx context.Context,
	studentID domaine.UserID,
	noteID string,
	input application.StudentFreeNoteInput,
) (application.StudentFreeNote, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	noteUUID, err := uuidValue(noteID)
	if err != nil {
		return application.StudentFreeNote{}, application.ErrStudentFreeNoteNotFound
	}
	subjectUUID, chapterUUID, lessonUUID, err := studentFreeNoteTargetUUIDs(input)
	if err != nil {
		return application.StudentFreeNote{}, application.ErrInvalidStudentFreeNote
	}
	boldRanges, err := json.Marshal(input.BoldRanges)
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("encoder les plages en gras de la note: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("ouvrir la transaction de mise à jour de note: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := validateStudentFreeNoteTargets(
		ctx, queries, studentUUID, subjectUUID, chapterUUID, lessonUUID,
	); err != nil {
		return application.StudentFreeNote{}, err
	}
	if _, err := queries.UpdateStudentFreeNote(ctx, genere.UpdateStudentFreeNoteParams{
		Content:        input.Content,
		ClassSubjectID: subjectUUID,
		ChapterID:      chapterUUID,
		LessonID:       lessonUUID,
		BoldRanges:     boldRanges,
		ID:             noteUUID,
		StudentUserID:  studentUUID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return application.StudentFreeNote{}, application.ErrStudentFreeNoteNotFound
		}
		return application.StudentFreeNote{}, fmt.Errorf("mettre à jour la note libre: %w", err)
	}
	note, err := readStudentFreeNote(ctx, queries, studentUUID, noteUUID)
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("valider la mise à jour de note: %w", err)
	}
	return note, nil
}

func (r *Repository) DeleteStudentFreeNote(
	ctx context.Context,
	studentID domaine.UserID,
	noteID string,
) error {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return err
	}
	noteUUID, err := uuidValue(noteID)
	if err != nil {
		return application.ErrStudentFreeNoteNotFound
	}
	rows, err := r.queries.DeleteStudentFreeNote(ctx, genere.DeleteStudentFreeNoteParams{
		ID:            noteUUID,
		StudentUserID: studentUUID,
	})
	if err != nil {
		return fmt.Errorf("supprimer la note libre: %w", err)
	}
	if rows == 0 {
		return application.ErrStudentFreeNoteNotFound
	}
	return nil
}

func studentFreeNoteTargetUUIDs(
	input application.StudentFreeNoteInput,
) (pgtype.UUID, pgtype.UUID, pgtype.UUID, error) {
	subjectUUID, err := optionalStudentFreeNoteUUID(input.ClassSubjectID)
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, pgtype.UUID{}, err
	}
	chapterUUID, err := optionalStudentFreeNoteUUID(input.ChapterID)
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, pgtype.UUID{}, err
	}
	lessonUUID, err := optionalStudentFreeNoteUUID(input.LessonID)
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, pgtype.UUID{}, err
	}
	if !subjectUUID.Valid && (chapterUUID.Valid || lessonUUID.Valid) {
		return pgtype.UUID{}, pgtype.UUID{}, pgtype.UUID{}, application.ErrInvalidStudentFreeNote
	}
	return subjectUUID, chapterUUID, lessonUUID, nil
}

func optionalStudentFreeNoteUUID(value string) (pgtype.UUID, error) {
	if value == "" {
		return pgtype.UUID{}, nil
	}
	return uuidValue(value)
}

func validateStudentFreeNoteTargets(
	ctx context.Context,
	queries *genere.Queries,
	studentUUID, subjectUUID, chapterUUID, lessonUUID pgtype.UUID,
) error {
	if !subjectUUID.Valid {
		return nil
	}
	allowed, err := queries.StudentCanUseFreeNoteTargets(
		ctx,
		genere.StudentCanUseFreeNoteTargetsParams{
			StudentUserID:  studentUUID,
			ClassSubjectID: subjectUUID,
			ChapterID:      chapterUUID,
			LessonID:       lessonUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("vérifier le rattachement de la note libre: %w", err)
	}
	if !allowed {
		return application.ErrStudentFreeNoteAssociationUnavailable
	}
	return nil
}

func readStudentFreeNote(
	ctx context.Context,
	queries *genere.Queries,
	studentUUID, noteUUID pgtype.UUID,
) (application.StudentFreeNote, error) {
	row, err := queries.GetStudentFreeNote(ctx, genere.GetStudentFreeNoteParams{
		ID:            noteUUID,
		StudentUserID: studentUUID,
	})
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("relire la note libre enregistrée: %w", err)
	}
	note, err := studentFreeNoteFromRow(row)
	if err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("convertir la note libre enregistrée: %w", err)
	}
	return note, nil
}

func studentFreeNoteFromRow(
	row genere.GetStudentFreeNoteRow,
) (application.StudentFreeNote, error) {
	id, err := uuidString(row.ID)
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	classSubjectID, err := optionalUUIDString(row.ClassSubjectID)
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	chapterID, err := optionalUUIDString(row.ChapterID)
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	lessonID, err := optionalUUIDString(row.LessonID)
	if err != nil {
		return application.StudentFreeNote{}, err
	}
	var boldRanges []application.StudentFreeNoteBoldRange
	if err := json.Unmarshal([]byte(row.BoldRanges), &boldRanges); err != nil {
		return application.StudentFreeNote{}, fmt.Errorf("décoder les plages en gras: %w", err)
	}
	if boldRanges == nil {
		boldRanges = []application.StudentFreeNoteBoldRange{}
	}
	return application.StudentFreeNote{
		ID:             id,
		Content:        row.Content,
		ClassSubjectID: classSubjectID,
		Subject:        row.Subject,
		ChapterID:      chapterID,
		ChapterTitle:   row.ChapterTitle,
		LessonID:       lessonID,
		LessonTitle:    row.LessonTitle,
		BoldRanges:     boldRanges,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}, nil
}

func studentFreeNoteFromListRow(
	row genere.ListStudentFreeNotesRow,
) (application.StudentFreeNote, error) {
	return studentFreeNoteFromRow(genere.GetStudentFreeNoteRow{
		ID:             row.ID,
		Content:        row.Content,
		ClassSubjectID: row.ClassSubjectID,
		Subject:        row.Subject,
		ChapterID:      row.ChapterID,
		ChapterTitle:   row.ChapterTitle,
		LessonID:       row.LessonID,
		LessonTitle:    row.LessonTitle,
		BoldRanges:     row.BoldRanges,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	})
}
