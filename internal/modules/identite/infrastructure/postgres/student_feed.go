package postgres

import (
	"context"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

func (r *Repository) ListStudentClassFeed(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.StudentFeedRevision, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	if _, err := r.pool.Exec(ctx, `SELECT process_due_class_feed_transitions()`); err != nil {
		return nil, fmt.Errorf("traiter les changements agenda échus: %w", err)
	}
	rows, err := r.queries.ListStudentClassFeedVersions(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les révisions du flux élève: %w", err)
	}
	revisions := make([]application.StudentFeedRevision, 0, len(rows))
	for _, row := range rows {
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de classe du flux: %w", err)
		}
		revisions = append(revisions, application.StudentFeedRevision{
			ClassID:            classID,
			MembershipRevision: row.MembershipRevision,
			Scope:              row.Scope,
			Revision:           row.Revision,
			UpdatedAt:          row.UpdatedAt.Time,
		})
	}
	return revisions, nil
}

func (r *Repository) ListStudentClassFeedTombstones(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.StudentFeedTombstone, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	tombstoneRows, err := r.queries.ListStudentClassFeedTombstones(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les suppressions du flux élève: %w", err)
	}
	tombstones := make([]application.StudentFeedTombstone, 0, len(tombstoneRows))
	for _, row := range tombstoneRows {
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de classe tombstone: %w", err)
		}
		entityID, err := uuidString(row.EntityID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant supprimé: %w", err)
		}
		tombstones = append(tombstones, application.StudentFeedTombstone{
			ClassID:   classID,
			Scope:     row.Scope,
			EntityID:  entityID,
			DeletedAt: row.DeletedAt.Time,
		})
	}
	return tombstones, nil
}

func (r *Repository) ListStudentClassFeedAlerts(
	ctx context.Context,
	studentID domaine.UserID,
	after *int64,
) (application.StudentFeedAlertBatch, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.StudentFeedAlertBatch{}, err
	}
	const eligible = `
		FROM class_feed_alerts AS alerts
		JOIN class_memberships
		  ON class_memberships.class_id = alerts.class_id
		 AND class_memberships.student_user_id = $1
		 AND class_memberships.status = 'active'
		WHERE alerts.available_at <= now()
		  AND alerts.created_at >= COALESCE(
		      class_memberships.decided_at,
		      class_memberships.requested_at
		  )
		  AND (
		      alerts.type NOT IN ('announcement', 'room_change')
		      OR EXISTS (
		          SELECT 1
		          FROM news
		          JOIN news_targets
		            ON news_targets.news_id = news.id
		           AND news_targets.class_id = alerts.class_id
		           AND (news_targets.role IS NULL OR news_targets.role = 'student')
		          WHERE news.id = alerts.entity_id
		            AND (news.expires_at IS NULL OR news.expires_at > now())
		      )
		  )
	`
	var latestCursor int64
	if err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(alerts.cursor), 0)
	`+eligible, studentUUID).Scan(&latestCursor); err != nil {
		return application.StudentFeedAlertBatch{}, fmt.Errorf("lire le curseur des alertes élève: %w", err)
	}

	query := `
		SELECT
			alerts.cursor,
			alerts.id::text,
			alerts.class_id::text,
			alerts.type,
			alerts.message,
			alerts.created_at
	`
	args := []any{studentUUID}
	if after == nil {
		query += `
			` + eligible + `
			ORDER BY alerts.cursor DESC
			LIMIT 50
		`
		query = `
			WITH latest_alerts AS (` + query + `)
			SELECT cursor, id, class_id, type, message, created_at
			FROM latest_alerts
			ORDER BY cursor
		`
	} else {
		query += eligible + `
			AND alerts.cursor > $2
			ORDER BY alerts.cursor
		`
		args = append(args, *after)
	}
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return application.StudentFeedAlertBatch{}, fmt.Errorf("lister les alertes du flux élève: %w", err)
	}
	defer rows.Close()

	batch := application.StudentFeedAlertBatch{
		Alerts:       make([]application.StudentFeedAlert, 0),
		LatestCursor: latestCursor,
	}
	if after != nil {
		batch.NextCursor = *after
	}
	for rows.Next() {
		var alert application.StudentFeedAlert
		if err := rows.Scan(
			&alert.Cursor,
			&alert.ID,
			&alert.ClassID,
			&alert.Type,
			&alert.Message,
			&alert.CreatedAt,
		); err != nil {
			return application.StudentFeedAlertBatch{}, fmt.Errorf("lire une alerte du flux élève: %w", err)
		}
		batch.Alerts = append(batch.Alerts, alert)
		batch.NextCursor = alert.Cursor
	}
	if err := rows.Err(); err != nil {
		return application.StudentFeedAlertBatch{}, fmt.Errorf("parcourir les alertes du flux élève: %w", err)
	}
	if after == nil && len(batch.Alerts) == 0 {
		batch.NextCursor = latestCursor
	}
	return batch, nil
}
