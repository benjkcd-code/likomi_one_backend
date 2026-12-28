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

// JoinClassWithToken consomme le jeton, crée une demande d'adhésion et ouvre
// la session dans une seule transaction.
//
// Le jeton n'est consommé qu'en cas de succès : un code de classe erroné ou une
// classe complète laisse le jeton intact, ce qui permet à l'élève de réessayer
// pendant les quinze minutes de validité.
func (r *Repository) JoinClassWithToken(
	ctx context.Context,
	tokenHash, joinCodeHash string,
	sessionTokenHash string,
	sessionExpiresAt time.Time,
) (application.ClassJoinOutcome, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("ouvrir la transaction de rattachement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	studentID, err := queries.ConsumeStudentJoinToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ClassJoinOutcome{}, application.ErrJoinTokenInvalid
	}
	if err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("consommer le jeton de rattachement: %w", err)
	}

	outcome, err := joinStudentToClass(ctx, queries, studentID, joinCodeHash)
	if err != nil {
		return application.ClassJoinOutcome{}, err
	}

	// La session élève naît du rattachement : sans elle, l'app ne peut pas lire
	// le cahier.
	if _, err := queries.CreateLoginSession(ctx, genere.CreateLoginSessionParams{
		UserID:    studentID,
		TokenHash: sessionTokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: sessionExpiresAt, Valid: true},
	}); err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("ouvrir la session de l'élève: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("valider le rattachement: %w", err)
	}
	return outcome, nil
}

func (r *Repository) JoinClassWithSession(
	ctx context.Context,
	studentID domaine.UserID,
	joinCodeHash string,
) (application.ClassJoinOutcome, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.ClassJoinOutcome{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("ouvrir la transaction de rattachement par session: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	outcome, err := joinStudentToClass(ctx, r.queries.WithTx(tx), studentUUID, joinCodeHash)
	if err != nil {
		return application.ClassJoinOutcome{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("valider le rattachement par session: %w", err)
	}
	return outcome, nil
}

func (r *Repository) ListStudentClassMemberships(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.StudentClassMembership, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListStudentClassMemberships(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les adhésions de l'élève: %w", err)
	}
	memberships := make([]application.StudentClassMembership, 0, len(rows))
	for _, row := range rows {
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
		}
		memberships = append(memberships, application.StudentClassMembership{
			ClassID:     classID,
			Status:      string(row.Status),
			RequestedAt: row.RequestedAt.Time,
		})
	}
	return memberships, nil
}

func joinStudentToClass(
	ctx context.Context,
	queries *genere.Queries,
	studentID pgtype.UUID,
	joinCodeHash string,
) (application.ClassJoinOutcome, error) {
	class, err := queries.FindClassByJoinCodeHash(ctx, joinCodeHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ClassJoinOutcome{}, application.ErrClassCodeInvalid
	}
	if err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("chercher la classe par code: %w", err)
	}

	now := time.Now().UTC()
	if class.ClosedAt.Valid {
		return application.ClassJoinOutcome{}, application.ErrClassClosed
	}
	if class.JoinCodeExpiresAt.Valid && !class.JoinCodeExpiresAt.Time.After(now) {
		return application.ClassJoinOutcome{}, application.ErrClassCodeExpired
	}

	status, err := queries.GetClassMembershipStatus(ctx, genere.GetClassMembershipStatusParams{
		ClassID:       class.ID,
		StudentUserID: studentID,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return application.ClassJoinOutcome{}, fmt.Errorf("lire le rattachement existant: %w", err)
	}
	needsRequest := classMembershipNeedsRequest(status, err)
	if needsRequest && class.Capacity.Valid &&
		class.ActiveStudents >= int64(class.Capacity.Int32) {
		return application.ClassJoinOutcome{}, application.ErrClassFull
	}

	membershipStatus := application.ClassMembershipActive
	if needsRequest {
		requested, err := queries.RequestClassMembership(
			ctx,
			genere.RequestClassMembershipParams{
				ClassID:       class.ID,
				StudentUserID: studentID,
			},
		)
		if err != nil {
			return application.ClassJoinOutcome{}, fmt.Errorf("créer la demande de rattachement: %w", err)
		}
		membershipStatus = string(requested.Status)
	}
	classID, err := uuidString(class.ID)
	if err != nil {
		return application.ClassJoinOutcome{}, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
	}
	return application.ClassJoinOutcome{
		Status:     membershipStatus,
		ClassID:    classID,
		ClassName:  class.Name,
		ClassLevel: class.Level,
		SchoolName: class.SchoolName,
	}, nil
}

func classMembershipNeedsRequest(
	status genere.ClassMembershipStatus,
	readErr error,
) bool {
	return errors.Is(readErr, pgx.ErrNoRows) ||
		(readErr == nil && status != genere.ClassMembershipStatusActive)
}

// ListClassJoinRequests liste les demandes en attente d'une classe du professeur.
func (r *Repository) ListClassJoinRequests(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
) ([]application.ClassJoinRequest, error) {
	classUUID, err := r.classManagedBy(ctx, teacherID, classID)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListClassJoinRequests(ctx, classUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les demandes de rattachement: %w", err)
	}
	requests := make([]application.ClassJoinRequest, 0, len(rows))
	for _, row := range rows {
		studentID, err := uuidString(row.StudentUserID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de l'élève: %w", err)
		}
		requests = append(requests, application.ClassJoinRequest{
			StudentID:   studentID,
			FirstName:   row.FirstName,
			LastName:    row.LastName,
			RequestedAt: row.RequestedAt.Time,
		})
	}
	return requests, nil
}

// DecideClassJoinRequest accepte ou refuse une demande d'une classe du professeur.
func (r *Repository) DecideClassJoinRequest(
	ctx context.Context,
	teacherID domaine.UserID,
	classID, studentID, decision string,
) error {
	classUUID, err := r.classManagedBy(ctx, teacherID, classID)
	if err != nil {
		return err
	}
	studentUUID, err := uuidValue(studentID)
	if err != nil {
		return application.ErrJoinRequestNotFound
	}
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ouvrir la transaction de décision de rattachement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	if decision == application.ClassMembershipActive {
		capacity, err := queries.LockClassForMembershipDecision(ctx, classUUID)
		if err != nil {
			return fmt.Errorf("verrouiller la classe avant approbation: %w", err)
		}
		activeStudents, err := queries.CountActiveClassMemberships(ctx, classUUID)
		if err != nil {
			return fmt.Errorf("compter les élèves actifs avant approbation: %w", err)
		}
		if capacity.Valid && activeStudents >= int64(capacity.Int32) {
			return application.ErrClassFull
		}
	}

	affectees, err := queries.DecideClassMembership(ctx, genere.DecideClassMembershipParams{
		Status:        genere.ClassMembershipStatus(decision),
		DecidedBy:     teacherUUID,
		ClassID:       classUUID,
		StudentUserID: studentUUID,
	})
	if err != nil {
		return fmt.Errorf("enregistrer la décision de rattachement: %w", err)
	}
	if affectees == 0 {
		return application.ErrJoinRequestNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider la décision de rattachement: %w", err)
	}
	return nil
}

// classManagedBy vérifie que la classe est bien gérée par le professeur.
func (r *Repository) classManagedBy(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
) (pgtype.UUID, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return pgtype.UUID{}, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return pgtype.UUID{}, application.ErrTeacherCourseNotFound
	}
	autorise, err := r.queries.TeacherCanManageClass(ctx, genere.TeacherCanManageClassParams{
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
	})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("vérifier la classe du professeur: %w", err)
	}
	if !autorise {
		return pgtype.UUID{}, application.ErrTeacherCourseClassNotAssigned
	}
	return classUUID, nil
}
