package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

var (
	_ application.StudentAgendaReader         = (*Repository)(nil)
	_ application.StudentHomeworkStatusWriter = (*Repository)(nil)
	_ application.TeacherAgendaWriter         = (*Repository)(nil)
)

func (r *Repository) SetStudentHomeworkDone(
	ctx context.Context,
	studentID domaine.UserID,
	homeworkID string,
	done bool,
) error {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return err
	}
	homeworkUUID, err := uuidValue(homeworkID)
	if err != nil {
		return application.ErrAgendaHomeworkNotFound
	}
	_, err = r.queries.SetStudentHomeworkStatus(ctx, genere.SetStudentHomeworkStatusParams{
		HomeworkID:    homeworkUUID,
		StudentUserID: studentUUID,
		IsDone:        done,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrAgendaHomeworkNotFound
	}
	if err != nil {
		return fmt.Errorf("enregistrer l'état du devoir: %w", err)
	}
	return nil
}

func (r *Repository) ReadStudentAgenda(
	ctx context.Context,
	studentID domaine.UserID,
	from, to time.Time,
) (application.StudentAgenda, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return application.StudentAgenda{}, err
	}
	dateRange := genere.ListStudentAgendaHomeworkParams{
		StudentUserID: studentUUID,
		FromDate:      pgtype.Timestamptz{Time: from, Valid: true},
		ToDate:        pgtype.Timestamptz{Time: to, Valid: true},
	}
	homeworkRows, err := r.queries.ListStudentAgendaHomework(ctx, dateRange)
	if err != nil {
		return application.StudentAgenda{}, fmt.Errorf("lister les devoirs de l'agenda: %w", err)
	}
	assessmentRange := genere.ListStudentAgendaAssessmentsParams{
		StudentUserID: studentUUID,
		FromDate:      dateRange.FromDate,
		ToDate:        dateRange.ToDate,
	}
	assessmentRows, err := r.queries.ListStudentAgendaAssessments(ctx, assessmentRange)
	if err != nil {
		return application.StudentAgenda{}, fmt.Errorf("lister les contrôles de l'agenda: %w", err)
	}
	topicRows, err := r.queries.ListStudentAgendaAssessmentTopics(
		ctx,
		genere.ListStudentAgendaAssessmentTopicsParams{
			StudentUserID: studentUUID,
			FromDate:      dateRange.FromDate,
			ToDate:        dateRange.ToDate,
		},
	)
	if err != nil {
		return application.StudentAgenda{}, fmt.Errorf("lister les sujets des contrôles: %w", err)
	}
	newsRows, err := r.queries.ListStudentAgendaNews(
		ctx,
		genere.ListStudentAgendaNewsParams{
			StudentUserID: studentUUID,
			FromDate:      dateRange.FromDate,
			ToDate:        dateRange.ToDate,
		},
	)
	if err != nil {
		return application.StudentAgenda{}, fmt.Errorf("lister les annonces de l'agenda: %w", err)
	}

	topicsByAssessment := make(map[pgtype.UUID][]application.StudentAgendaTopic)
	for _, row := range topicRows {
		var chapterID string
		if row.ChapterID.Valid {
			chapterID, err = uuidString(row.ChapterID)
			if err != nil {
				return application.StudentAgenda{}, fmt.Errorf("convertir le chapitre du contrôle: %w", err)
			}
		}
		topicsByAssessment[row.AssessmentID] = append(
			topicsByAssessment[row.AssessmentID],
			application.StudentAgendaTopic{
				Title:     row.Title,
				Detail:    row.Detail,
				ChapterID: chapterID,
			},
		)
	}

	agenda := application.StudentAgenda{
		Events:   make([]application.StudentAgendaEvent, 0, len(assessmentRows)+len(newsRows)),
		Homework: make([]application.StudentAgendaHomework, 0, len(homeworkRows)),
	}
	for _, row := range assessmentRows {
		id, err := uuidString(row.ID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir l'identifiant du contrôle: %w", err)
		}
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir la classe du contrôle: %w", err)
		}
		agenda.Events = append(agenda.Events, application.StudentAgendaEvent{
			ID:        id,
			Type:      "assessment",
			ClassID:   classID,
			Kind:      "test",
			Subject:   row.Subject,
			Title:     row.Title,
			Summary:   row.Summary,
			Material:  row.Material,
			StartsAt:  row.ScheduledAt.Time,
			CreatedAt: row.CreatedAt.Time,
			Topics:    topicsByAssessment[row.ID],
		})
	}
	for _, row := range newsRows {
		id, err := uuidString(row.ID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir l'identifiant de l'annonce: %w", err)
		}
		classIDs := make([]string, 0, len(row.ClassIds))
		for _, rawClassID := range row.ClassIds {
			classID, err := uuidString(rawClassID)
			if err != nil {
				return application.StudentAgenda{}, fmt.Errorf("convertir une classe cible de l'annonce: %w", err)
			}
			classIDs = append(classIDs, classID)
		}
		var expiresAt *time.Time
		if row.ExpiresAt.Valid {
			value := row.ExpiresAt.Time
			expiresAt = &value
		}
		agenda.Events = append(agenda.Events, application.StudentAgendaEvent{
			ID:          id,
			Type:        "announcement",
			ClassIDs:    classIDs,
			Kind:        string(row.Kind),
			Subject:     row.Subject,
			TeacherName: row.TeacherName,
			Title:       row.Title,
			Body:        row.Body,
			StartsAt:    row.StartsAt.Time,
			ExpiresAt:   expiresAt,
			CreatedAt:   row.CreatedAt.Time,
			Urgent:      row.Urgent,
			Topics:      []application.StudentAgendaTopic{},
		})
	}
	sort.Slice(agenda.Events, func(i, j int) bool {
		if agenda.Events[i].StartsAt.Equal(agenda.Events[j].StartsAt) {
			return agenda.Events[i].ID < agenda.Events[j].ID
		}
		return agenda.Events[i].StartsAt.Before(agenda.Events[j].StartsAt)
	})
	for _, row := range homeworkRows {
		id, err := uuidString(row.ID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir l'identifiant du devoir: %w", err)
		}
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir la classe du devoir: %w", err)
		}
		exerciseID, err := optionalUUIDString(row.ExerciseID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir l'exercice du devoir: %w", err)
		}
		lessonID, err := optionalUUIDString(row.LessonID)
		if err != nil {
			return application.StudentAgenda{}, fmt.Errorf("convertir la leçon du devoir: %w", err)
		}
		agenda.Homework = append(agenda.Homework, application.StudentAgendaHomework{
			ID:           id,
			ClassID:      classID,
			Subject:      row.Subject,
			Title:        row.Title,
			Instructions: row.Instructions,
			AssignedAt:   row.AssignedAt.Time,
			DueAt:        row.DueAt.Time,
			ExerciseID:   exerciseID,
			LessonID:     lessonID,
			Platform:     row.Platform.String,
			Done:         row.Done,
		})
	}
	return agenda, nil
}

func (r *Repository) CreateTeacherHomework(
	ctx context.Context,
	teacherID domaine.UserID,
	input application.TeacherHomeworkInput,
) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("ouvrir la transaction du devoir: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	teacherUUID, classSubjectUUID, err := r.authorizedAgendaSubject(
		ctx, queries, teacherID, input.ClassID, input.SubjectID,
	)
	if err != nil {
		return "", err
	}
	var lessonID, exerciseID pgtype.UUID
	if input.LessonID != "" {
		lessonID, err = uuidValue(input.LessonID)
		if err != nil {
			return "", application.ErrInvalidTeacherAgendaItem
		}
	}
	if input.ExerciseID != "" {
		exerciseID, err = uuidValue(input.ExerciseID)
		if err != nil {
			return "", application.ErrInvalidTeacherAgendaItem
		}
	}

	if err := verifyAgendaHomeworkTargets(ctx, tx, classSubjectUUID, lessonID, exerciseID); err != nil {
		return "", err
	}
	instructions := optionalText(input.Instructions)
	platform := optionalText(input.Platform)
	row, err := queries.CreateTeacherHomework(ctx, genere.CreateTeacherHomeworkParams{
		ClassSubjectID: classSubjectUUID,
		LessonID:       lessonID,
		ExerciseID:     exerciseID,
		CreatedBy:      teacherUUID,
		Title:          input.Title,
		Instructions:   instructions,
		DueAt:          pgtype.Timestamptz{Time: input.DueAt, Valid: true},
		Platform:       platform,
	})
	if err != nil {
		return "", fmt.Errorf("créer le devoir: %w", err)
	}
	classUUID, err := uuidValue(input.ClassID)
	if err != nil {
		return "", application.ErrInvalidTeacherAgendaItem
	}
	if err := touchClassFeedVersionTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeAgenda,
	); err != nil {
		return "", fmt.Errorf("incrémenter la révision de l'agenda: %w", err)
	}
	if err := addClassFeedAlertTx(
		ctx, tx, classUUID, row.ID, "homework",
		"Un nouveau devoir est disponible : "+input.Title+".", nil,
	); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("valider la création du devoir: %w", err)
	}
	return uuidString(row.ID)
}

func (r *Repository) CreateTeacherAssessment(
	ctx context.Context,
	teacherID domaine.UserID,
	input application.TeacherAssessmentInput,
) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("ouvrir la transaction du contrôle: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	teacherUUID, classSubjectUUID, err := r.authorizedAgendaSubject(
		ctx, queries, teacherID, input.ClassID, input.SubjectID,
	)
	if err != nil {
		return "", err
	}

	for _, topic := range input.Topics {
		if topic.ChapterID == "" {
			continue
		}
		chapterUUID, err := uuidValue(topic.ChapterID)
		if err != nil {
			return "", application.ErrInvalidTeacherAgendaItem
		}
		var belongs bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM syllabus_chapters
				WHERE id = $1 AND class_subject_id = $2
			)
		`, chapterUUID, classSubjectUUID).Scan(&belongs); err != nil {
			return "", fmt.Errorf("vérifier le chapitre du contrôle: %w", err)
		}
		if !belongs {
			return "", application.ErrInvalidTeacherAgendaItem
		}
	}

	row, err := queries.CreateTeacherAssessment(ctx, genere.CreateTeacherAssessmentParams{
		ClassSubjectID: classSubjectUUID,
		CreatedBy:      teacherUUID,
		Title:          input.Title,
		Summary:        optionalText(input.Summary),
		ScheduledAt:    pgtype.Timestamptz{Time: input.ScheduledAt, Valid: true},
		Material:       optionalText(input.Material),
		Announced:      true,
	})
	if err != nil {
		return "", fmt.Errorf("créer le contrôle: %w", err)
	}
	for index, topic := range input.Topics {
		var chapterID pgtype.UUID
		if topic.ChapterID != "" {
			chapterID, err = uuidValue(topic.ChapterID)
			if err != nil {
				return "", application.ErrInvalidTeacherAgendaItem
			}
		}
		if err := queries.CreateAssessmentTopic(ctx, genere.CreateAssessmentTopicParams{
			AssessmentID: row.ID,
			Title:        topic.Title,
			Detail:       optionalText(topic.Detail),
			ChapterID:    chapterID,
			SortOrder:    int32(index),
		}); err != nil {
			return "", fmt.Errorf("créer un sujet de contrôle: %w", err)
		}
	}
	classUUID, err := uuidValue(input.ClassID)
	if err != nil {
		return "", application.ErrInvalidTeacherAgendaItem
	}
	if err := touchClassFeedVersionTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeAgenda,
	); err != nil {
		return "", fmt.Errorf("incrémenter la révision de l'agenda: %w", err)
	}
	if err := addClassFeedAlertTx(
		ctx, tx, classUUID, row.ID, "assessment",
		"Une nouvelle évaluation est prévue : "+input.Title+".", nil,
	); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("valider la création du contrôle: %w", err)
	}
	return uuidString(row.ID)
}

func (r *Repository) CreateTeacherAnnouncement(
	ctx context.Context,
	teacherID domaine.UserID,
	input application.TeacherAnnouncementInput,
) (string, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return "", err
	}
	classUUID, err := uuidValue(input.ClassID)
	if err != nil {
		return "", application.ErrInvalidTeacherAgendaItem
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("ouvrir la transaction de l'annonce: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	allowed, err := r.queries.WithTx(tx).TeacherCanManageAgendaClass(
		ctx,
		genere.TeacherCanManageAgendaClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		},
	)
	if err != nil {
		return "", fmt.Errorf("vérifier le droit de publier une annonce: %w", err)
	}
	if !allowed {
		return "", application.ErrAgendaClassNotAssigned
	}
	queries := r.queries.WithTx(tx)
	_, subjectUUID, err := r.authorizedAgendaSubject(
		ctx,
		queries,
		teacherID,
		input.ClassID,
		input.SubjectID,
	)
	if err != nil {
		return "", err
	}

	var startsAt pgtype.Timestamptz
	if input.StartsAt != nil {
		startsAt = pgtype.Timestamptz{Time: *input.StartsAt, Valid: true}
	}
	row, err := queries.CreateTeacherNews(ctx, genere.CreateTeacherNewsParams{
		AuthorUserID:    teacherUUID,
		ClassSubjectID:  subjectUUID,
		Kind:            genere.NewsKind(input.Kind),
		Title:           input.Title,
		Body:            input.Body,
		Urgent:          input.Urgent,
		UpdatesNotebook: input.UpdatesNotebook,
		StartsAt:        startsAt,
		DurationHours:   int32(input.DisplayDurationHours),
	})
	if err != nil {
		return "", fmt.Errorf("créer l'annonce: %w", err)
	}
	for _, recipient := range []struct {
		enabled bool
		role    genere.AccountRole
	}{
		{enabled: input.ToStudents, role: genere.AccountRoleStudent},
		{enabled: input.ToParents, role: genere.AccountRoleParent},
	} {
		if !recipient.enabled {
			continue
		}
		if err := queries.CreateTeacherNewsClassTarget(ctx, genere.CreateTeacherNewsClassTargetParams{
			NewsID:  row.ID,
			ClassID: classUUID,
			Role:    recipient.role,
		}); err != nil {
			return "", fmt.Errorf("cibler l'annonce vers les destinataires: %w", err)
		}
	}
	if err := touchClassFeedVersionTx(
		ctx,
		tx,
		classUUID,
		application.FeedScopeAgenda,
	); err != nil {
		return "", fmt.Errorf("incrémenter la révision de l'agenda: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("valider la création de l'annonce: %w", err)
	}
	return uuidString(row.ID)
}

func (r *Repository) authorizedAgendaSubject(
	ctx context.Context,
	queries *genere.Queries,
	teacherID domaine.UserID,
	classID, subjectID string,
) (pgtype.UUID, pgtype.UUID, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, application.ErrAgendaSubjectNotFound
	}
	subjectUUID, err := uuidValue(subjectID)
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, application.ErrAgendaSubjectNotFound
	}
	allowed, err := queries.TeacherCanManageAgendaSubject(
		ctx,
		genere.TeacherCanManageAgendaSubjectParams{
			ClassSubjectID: subjectUUID,
			ClassID:        classUUID,
			TeacherUserID:  teacherUUID,
		},
	)
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, fmt.Errorf("vérifier le droit de gérer la matière: %w", err)
	}
	if !allowed {
		return pgtype.UUID{}, pgtype.UUID{}, application.ErrAgendaSubjectNotFound
	}
	return teacherUUID, subjectUUID, nil
}

func verifyAgendaHomeworkTargets(
	ctx context.Context,
	tx pgx.Tx,
	subjectID, lessonID, exerciseID pgtype.UUID,
) error {
	if lessonID.Valid {
		var belongs bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM lessons
				WHERE id = $1 AND class_subject_id = $2
			)
		`, lessonID, subjectID).Scan(&belongs); err != nil {
			return fmt.Errorf("vérifier la leçon du devoir: %w", err)
		}
		if !belongs {
			return application.ErrInvalidTeacherAgendaItem
		}
	}
	if exerciseID.Valid {
		var belongs bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM exercises
				JOIN lessons ON lessons.id = exercises.lesson_id
				WHERE exercises.id = $1 AND lessons.class_subject_id = $2
			)
		`, exerciseID, subjectID).Scan(&belongs); err != nil {
			return fmt.Errorf("vérifier l'exercice du devoir: %w", err)
		}
		if !belongs {
			return application.ErrInvalidTeacherAgendaItem
		}
	}
	return nil
}

func optionalUUIDString(value pgtype.UUID) (string, error) {
	if !value.Valid {
		return "", nil
	}
	return uuidString(value)
}

func optionalText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
