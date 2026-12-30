package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

func (r *Repository) ReadTeacherClassAttendance(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
	day time.Time,
) ([]application.TeacherClassAttendanceRecord, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return nil, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return nil, application.ErrTeacherCourseNotFound
	}
	if _, err := r.classManagedBy(ctx, teacherID, classID); err != nil {
		return nil, err
	}

	rows, err := r.queries.ListTeacherClassAttendance(
		ctx,
		genere.ListTeacherClassAttendanceParams{
			ClassID:        classUUID,
			AttendanceDate: pgtype.Date{Time: day, Valid: true},
			TeacherUserID:  teacherUUID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("lire les présences de la classe: %w", err)
	}
	records := make([]application.TeacherClassAttendanceRecord, 0, len(rows))
	for _, row := range rows {
		studentID, err := uuidString(row.StudentUserID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de l'élève: %w", err)
		}
		records = append(records, application.TeacherClassAttendanceRecord{
			StudentID: studentID,
			Status:    string(row.Status),
		})
	}
	return records, nil
}

func (r *Repository) ReplaceTeacherClassAttendance(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
	day time.Time,
	records []application.TeacherClassAttendanceRecord,
) error {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return application.ErrTeacherCourseNotFound
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("ouvrir la transaction des présences: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	allowed, err := queries.TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("vérifier l'accès à la classe pour les présences: %w", err)
	}
	if !allowed {
		return application.ErrTeacherCourseClassNotAssigned
	}
	activeStudents, err := queries.ListClassStudents(
		ctx,
		genere.ListClassStudentsParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return fmt.Errorf("vérifier la liste des élèves pour les présences: %w", err)
	}
	activeIDs := make(map[string]struct{}, len(activeStudents))
	for _, student := range activeStudents {
		id, err := uuidString(student.StudentUserID)
		if err != nil {
			return fmt.Errorf("convertir l'identifiant de l'élève: %w", err)
		}
		activeIDs[id] = struct{}{}
	}
	if len(activeIDs) != len(records) {
		return application.ErrTeacherClassAttendanceRosterChanged
	}

	date := pgtype.Date{Time: day, Valid: true}
	for _, record := range records {
		studentUUID, err := uuidValue(record.StudentID)
		if err != nil {
			return application.ErrInvalidTeacherClassAttendance
		}
		if _, active := activeIDs[record.StudentID]; !active {
			return application.ErrTeacherClassAttendanceRosterChanged
		}
		var status genere.AttendanceStatus
		switch record.Status {
		case "present":
			status = genere.AttendanceStatusPresent
		case "absent":
			status = genere.AttendanceStatusAbsent
		default:
			return application.ErrInvalidTeacherClassAttendance
		}
		if err := queries.UpsertTeacherClassAttendanceRecord(
			ctx,
			genere.UpsertTeacherClassAttendanceRecordParams{
				ClassID:        classUUID,
				AttendanceDate: date,
				StudentUserID:  studentUUID,
				Status:         status,
				MarkedBy:       teacherUUID,
			},
		); err != nil {
			return fmt.Errorf("enregistrer la présence de l'élève: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("valider les présences de la classe: %w", err)
	}
	return nil
}
