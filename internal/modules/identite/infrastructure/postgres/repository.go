package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

type Repository struct {
	queries *genere.Queries
	pool    *pgxpool.Pool
}

var (
	_ application.UserReader                  = (*Repository)(nil)
	_ application.StudentAccountWriter        = (*Repository)(nil)
	_ application.TeacherAccountWriter        = (*Repository)(nil)
	_ application.TeacherClassWriter          = (*Repository)(nil)
	_ application.TeacherCourseReader         = (*Repository)(nil)
	_ application.TeacherCourseWriter         = (*Repository)(nil)
	_ application.StudentNotebookReader       = (*Repository)(nil)
	_ application.StudentScheduleReader       = (*Repository)(nil)
	_ application.SacRepository               = (*Repository)(nil)
	_ application.ClassSacDocumentsRepository = (*Repository)(nil)
	_ application.CourseSourceRepository      = (*Repository)(nil)
	_ application.ClassJoinRepository         = (*Repository)(nil)
	_ application.TeacherClassDetailReader    = (*Repository)(nil)
	_ application.ClassSyllabusWriter         = (*Repository)(nil)
	_ application.ClassStudentReader          = (*Repository)(nil)
	_ application.ClassSubjectRepository      = (*Repository)(nil)
	_ application.LoginRepository             = (*Repository)(nil)
	_ application.TeacherLoginCodeWriter      = (*Repository)(nil)
	_ application.TeacherDashboardReader      = (*Repository)(nil)
	_ application.ProfileReader               = (*Repository)(nil)
	_ application.RoleRepository              = (*Repository)(nil)
	_ application.PreferencesRepository       = (*Repository)(nil)
	_ application.SessionRepository           = (*Repository)(nil)
	_ application.StudentFeedReader           = (*Repository)(nil)
	_ application.AdminCatalogReader          = (*Repository)(nil)

	_ application.AdminTeacherRegistrationCodeWriter = (*Repository)(nil)
)

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, fmt.Errorf("le pool PostgreSQL est requis")
	}
	return &Repository{queries: genere.New(pool), pool: pool}, nil
}

func (r *Repository) ReadUser(ctx context.Context, id domaine.UserID) (domaine.User, error) {
	dbID, err := uuidValue(id.String())
	if err != nil {
		return domaine.User{}, err
	}

	row, err := r.queries.GetUser(ctx, dbID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaine.User{}, domaine.ErrUserNotFound
	}
	if err != nil {
		return domaine.User{}, fmt.Errorf("lire l'utilisateur: %w", err)
	}
	user, err := userFromRow(row)
	if err != nil {
		return domaine.User{}, fmt.Errorf("convertir l'utilisateur PostgreSQL: %w", err)
	}
	return user, nil
}

func (r *Repository) CreateStudentAccount(
	ctx context.Context,
	user domaine.User,
	joinTokenHash string,
	joinTokenExpiresAt time.Time,
	sessionTokenHash string,
	sessionExpiresAt time.Time,
) (domaine.UserID, time.Time, bool, error) {
	var phone, email pgtype.Text
	var gender pgtype.Text
	if user.Phone != nil {
		phone = pgtype.Text{String: *user.Phone, Valid: true}
	}
	if user.Email != nil {
		email = pgtype.Text{String: *user.Email, Valid: true}
	}
	if user.Gender != nil {
		gender = pgtype.Text{String: *user.Gender, Valid: true}
	}
	var birthDate pgtype.Date
	if user.BirthDate != nil {
		birthDate = pgtype.Date{Time: *user.BirthDate, Valid: true}
	}
	var termsAcceptedAt pgtype.Timestamptz
	if user.TermsAcceptedAt != nil {
		termsAcceptedAt = pgtype.Timestamptz{Time: *user.TermsAcceptedAt, Valid: true}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("ouvrir la transaction de création du compte élève: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	row, err := queries.CreateStudentAccount(ctx, genere.CreateStudentAccountParams{
		FirstName:       user.FirstName,
		LastName:        user.LastName,
		Phone:           phone,
		Email:           email,
		Gender:          gender,
		BirthDate:       birthDate,
		TermsAcceptedAt: termsAcceptedAt,
	})
	if err != nil {
		if pgErr := new(pgconn.PgError); errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch pgErr.ConstraintName {
			case "users_phone_unique", "users_email_unique":
				return "", time.Time{}, false, application.ErrAccountContactConflict
			}
		}
		return "", time.Time{}, false, fmt.Errorf("créer le compte élève: %w", err)
	}
	id, err := uuidString(row.ID)
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("convertir l'identifiant du compte créé: %w", err)
	}

	// Le jeton de rattachement est une fonctionnalité additionnelle : tant que
	// la migration n'est pas appliquée, l'inscription reste possible et le
	// rattachement à une classe est simplement indisponible.
	jetonEnregistre := false
	if joinTokenHash != "" {
		if _, err := tx.Exec(ctx, "SAVEPOINT optional_student_join_token"); err != nil {
			return "", time.Time{}, false, fmt.Errorf("préparer l'enregistrement du jeton de rattachement: %w", err)
		}
		erreurJeton := queries.CreateStudentJoinToken(ctx, genere.CreateStudentJoinTokenParams{
			UserID:    row.ID,
			TokenHash: joinTokenHash,
			ExpiresAt: pgtype.Timestamptz{Time: joinTokenExpiresAt, Valid: true},
		})
		if erreurJeton != nil {
			if !tableAbsente(erreurJeton) {
				return "", time.Time{}, false, fmt.Errorf(
					"enregistrer le jeton de rattachement: %w", erreurJeton)
			}
			if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT optional_student_join_token"); err != nil {
				return "", time.Time{}, false, fmt.Errorf("annuler l'enregistrement facultatif du jeton: %w", err)
			}
		} else {
			jetonEnregistre = true
		}
		if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT optional_student_join_token"); err != nil {
			return "", time.Time{}, false, fmt.Errorf("terminer l'enregistrement du jeton de rattachement: %w", err)
		}
	}

	if sessionTokenHash == "" || sessionExpiresAt.IsZero() {
		return "", time.Time{}, false, errors.New("les informations de session élève sont requises")
	}
	if _, err := queries.CreateLoginSession(ctx, genere.CreateLoginSessionParams{
		UserID:    row.ID,
		TokenHash: sessionTokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: sessionExpiresAt, Valid: true},
	}); err != nil {
		return "", time.Time{}, false, fmt.Errorf("créer la session du compte élève: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, false, fmt.Errorf("valider la création du compte élève: %w", err)
	}
	return domaine.UserID(id), row.CreatedAt.Time, jetonEnregistre, nil
}

func (r *Repository) CreateTeacherAccount(ctx context.Context, user domaine.User, codeHash, tokenHash string, sessionExpiresAt time.Time) (domaine.UserID, string, string, time.Time, error) {
	var phone, email pgtype.Text
	if user.Phone != nil {
		phone = pgtype.Text{String: *user.Phone, Valid: true}
	}
	if user.Email != nil {
		email = pgtype.Text{String: *user.Email, Valid: true}
	}
	var birthDate pgtype.Date
	if user.BirthDate != nil {
		birthDate = pgtype.Date{Time: *user.BirthDate, Valid: true}
	}
	var termsAcceptedAt pgtype.Timestamptz
	if user.TermsAcceptedAt != nil {
		termsAcceptedAt = pgtype.Timestamptz{Time: *user.TermsAcceptedAt, Valid: true}
	}

	row, err := r.queries.CreateTeacherAccountWithCode(ctx, genere.CreateTeacherAccountWithCodeParams{
		CodeHash:        codeHash,
		FirstName:       user.FirstName,
		LastName:        user.LastName,
		Phone:           phone,
		Email:           email,
		BirthDate:       birthDate,
		TermsAcceptedAt: termsAcceptedAt,
		TokenHash:       tokenHash,
		ExpiresAt:       pgtype.Timestamptz{Time: sessionExpiresAt, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", time.Time{}, application.ErrInvalidTeacherCode
	}
	if err != nil {
		if isUniqueContactConflict(err) {
			return "", "", "", time.Time{}, application.ErrAccountContactConflict
		}
		return "", "", "", time.Time{}, fmt.Errorf("créer le compte professeur: %w", err)
	}
	id, err := uuidString(row.ID)
	if err != nil {
		return "", "", "", time.Time{}, fmt.Errorf("convertir l'identifiant du compte professeur: %w", err)
	}
	schoolID, err := uuidString(row.SchoolID)
	if err != nil {
		return "", "", "", time.Time{}, fmt.Errorf("convertir l'identifiant de l'établissement: %w", err)
	}
	return domaine.UserID(id), schoolID, row.SchoolName, row.CreatedAt.Time, nil
}

func (r *Repository) AddTeacherSchool(
	ctx context.Context,
	teacherID domaine.UserID,
	codeHash string,
) (application.TeacherSchool, error) {
	userID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.TeacherSchool{}, err
	}
	row, err := r.queries.AddTeacherSchoolWithCode(ctx, genere.AddTeacherSchoolWithCodeParams{
		CodeHash:      codeHash,
		TeacherUserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.TeacherSchool{}, application.ErrInvalidTeacherCode
	}
	if err != nil {
		if pgErr := new(pgconn.PgError); errors.As(err, &pgErr) &&
			pgErr.Code == "23505" && pgErr.ConstraintName == "school_teachers_pkey" {
			return application.TeacherSchool{}, application.ErrTeacherSchoolAlreadyAssigned
		}
		return application.TeacherSchool{}, fmt.Errorf("rattacher l'établissement au professeur: %w", err)
	}
	id, err := uuidString(row.ID)
	if err != nil {
		return application.TeacherSchool{}, fmt.Errorf("convertir l'identifiant de l'établissement: %w", err)
	}
	return application.TeacherSchool{ID: id, Name: row.Name}, nil
}

func (r *Repository) ListTeacherSchools(
	ctx context.Context,
	teacherID domaine.UserID,
) ([]application.TeacherSchool, error) {
	userID, err := uuidValue(teacherID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListTeacherSchools(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("lire les établissements du professeur: %w", err)
	}
	schools := make([]application.TeacherSchool, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de l'établissement: %w", err)
		}
		schools = append(schools, application.TeacherSchool{ID: id, Name: row.Name})
	}
	return schools, nil
}

func isUniqueContactConflict(err error) bool {
	pgErr := new(pgconn.PgError)
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return pgErr.ConstraintName == "users_phone_unique" || pgErr.ConstraintName == "users_email_unique"
}

func (r *Repository) ReadProfile(ctx context.Context, id domaine.UserID) (domaine.User, error) {
	return r.ReadUser(ctx, id)
}

func (r *Repository) ReadTeacherDashboard(
	ctx context.Context,
	id domaine.UserID,
	day time.Time,
) (application.TeacherDashboardData, error) {
	userID, err := uuidValue(id.String())
	if err != nil {
		return application.TeacherDashboardData{}, err
	}
	dashboard := application.TeacherDashboardData{
		Classes:       []application.TeacherDashboardClass{},
		Lessons:       []application.TeacherDashboardLesson{},
		SyllabusItems: []application.TeacherDashboardSyllabusItem{},
	}
	classes, err := r.queries.ListTeacherDashboardClasses(ctx, userID)
	if err != nil {
		return application.TeacherDashboardData{}, fmt.Errorf("lire les classes du professeur: %w", err)
	}
	for _, row := range classes {
		classID, err := uuidString(row.ID)
		if err != nil {
			return application.TeacherDashboardData{}, fmt.Errorf("convertir l'identifiant de classe: %w", err)
		}
		dashboard.Classes = append(dashboard.Classes, application.TeacherDashboardClass{
			ID:           classID,
			Name:         row.Name,
			Level:        row.Level,
			SchoolName:   row.SchoolName,
			StudentCount: row.StudentCount,
			MaleCount:    row.MaleCount,
			FemaleCount:  row.FemaleCount,
		})
	}

	lessons, err := r.queries.ListTeacherDashboardLessons(ctx, genere.ListTeacherDashboardLessonsParams{
		TeacherUserID: userID,
		Day:           pgtype.Date{Time: day, Valid: true},
	})
	if err != nil {
		return application.TeacherDashboardData{}, fmt.Errorf("lire les cours du professeur: %w", err)
	}
	for _, row := range lessons {
		lessonID, err := uuidString(row.ID)
		if err != nil {
			return application.TeacherDashboardData{}, fmt.Errorf("convertir l'identifiant de cours: %w", err)
		}
		dashboard.Lessons = append(dashboard.Lessons, application.TeacherDashboardLesson{
			ID:          lessonID,
			Title:       row.Title,
			StartsAt:    row.StartsAt.Time,
			EndsAt:      row.EndsAt.Time,
			Room:        row.Room,
			ClassName:   row.ClassName,
			SubjectName: row.SubjectName,
			SchoolName:  row.SchoolName,
			Status:      row.LessonStatus,
		})
	}

	syllabusRows, err := r.pool.Query(ctx, `
		WITH teacher_classes AS (
			SELECT class_teachers.class_id
			FROM class_teachers
			WHERE class_teachers.teacher_user_id = $1
			UNION
			SELECT class_subjects.class_id
			FROM class_subjects
			WHERE class_subjects.teacher_user_id = $1
		)
		SELECT
			syllabus_chapters.id,
			classes.name,
			class_subjects.name,
			COALESCE(schools.name, ''),
			syllabus_chapters.title,
			syllabus_chapters.sort_order + 1,
			COALESCE(syllabus_chapters.scheduled_on, $2::date),
			(syllabus_chapters.scheduled_on < $2::date) AS overdue,
			syllabus_parts.title,
			syllabus_parts.is_completed
		FROM teacher_classes
		JOIN classes ON classes.id = teacher_classes.class_id
		JOIN class_subjects ON class_subjects.class_id = classes.id
		JOIN syllabus_chapters ON syllabus_chapters.class_subject_id = class_subjects.id
		LEFT JOIN syllabus_parts
		  ON syllabus_parts.chapter_id = syllabus_chapters.id
		 AND (
			syllabus_chapters.scheduled_on IS NULL
			OR syllabus_chapters.scheduled_on >= $2::date
			OR NOT syllabus_parts.is_completed
		 )
		LEFT JOIN schools ON schools.id = classes.school_id
		WHERE classes.closed_at IS NULL
		  AND (
			syllabus_chapters.scheduled_on = $2::date
			OR (
				syllabus_chapters.scheduled_on IS NULL
				AND syllabus_chapters.weekday = $3
			)
			OR (
				syllabus_chapters.scheduled_on < $2::date
				AND EXISTS (
					SELECT 1
					FROM syllabus_parts AS incomplete_parts
					WHERE incomplete_parts.chapter_id = syllabus_chapters.id
					  AND NOT incomplete_parts.is_completed
				)
			)
		  )
		ORDER BY overdue, scheduled_on DESC, classes.id,
		         class_subjects.id, syllabus_chapters.sort_order,
		         syllabus_parts.sort_order
	`, userID, pgtype.Date{Time: day, Valid: true}, dashboardWeekday(day))
	if err != nil {
		return application.TeacherDashboardData{}, fmt.Errorf("lire les chapitres du jour du professeur: %w", err)
	}
	defer syllabusRows.Close()
	itemIndexes := make(map[string]int)
	for syllabusRows.Next() {
		var chapterID pgtype.UUID
		var className, subjectName, schoolName, chapterTitle string
		var chapterNumber int32
		var scheduledOn time.Time
		var overdue bool
		var subtitle pgtype.Text
		var completed pgtype.Bool
		if err := syllabusRows.Scan(
			&chapterID,
			&className,
			&subjectName,
			&schoolName,
			&chapterTitle,
			&chapterNumber,
			&scheduledOn,
			&overdue,
			&subtitle,
			&completed,
		); err != nil {
			return application.TeacherDashboardData{}, fmt.Errorf("lire un chapitre du tableau de bord: %w", err)
		}
		id, err := uuidString(chapterID)
		if err != nil {
			return application.TeacherDashboardData{}, fmt.Errorf("convertir l'identifiant de chapitre: %w", err)
		}
		index, exists := itemIndexes[id]
		if !exists {
			index = len(dashboard.SyllabusItems)
			itemIndexes[id] = index
			dashboard.SyllabusItems = append(dashboard.SyllabusItems, application.TeacherDashboardSyllabusItem{
				ID:                 id,
				ChapterNumber:      chapterNumber,
				ChapterTitle:       chapterTitle,
				Subtitles:          []string{},
				CompletedSubtitles: []string{},
				ClassName:          className,
				SubjectName:        subjectName,
				SchoolName:         schoolName,
				ScheduledOn:        scheduledOn,
				Overdue:            overdue,
			})
		}
		if subtitle.Valid {
			item := &dashboard.SyllabusItems[index]
			item.Subtitles = append(item.Subtitles, subtitle.String)
			if completed.Valid && completed.Bool {
				item.CompletedSubtitles = append(item.CompletedSubtitles, subtitle.String)
			}
		}
	}
	if err := syllabusRows.Err(); err != nil {
		return application.TeacherDashboardData{}, fmt.Errorf("parcourir les chapitres du tableau de bord: %w", err)
	}

	recurringRows, err := r.pool.Query(ctx, `
		WITH teacher_classes AS (
			SELECT class_teachers.class_id
			FROM class_teachers
			WHERE class_teachers.teacher_user_id = $1
			UNION
			SELECT class_subjects.class_id
			FROM class_subjects
			WHERE class_subjects.teacher_user_id = $1
		)
		SELECT
			classes.name,
			class_subjects.name,
			COALESCE(schools.name, ''),
			class_subject_schedule_slots.time_label,
			class_subject_schedule_slots.room,
			today_chapters.title
		FROM teacher_classes
		JOIN classes ON classes.id = teacher_classes.class_id
		JOIN class_subjects ON class_subjects.class_id = classes.id
		JOIN class_subject_schedule_slots
		  ON class_subject_schedule_slots.class_subject_id = class_subjects.id
		 AND class_subject_schedule_slots.weekday = $2
		JOIN LATERAL (
			SELECT syllabus_chapters.title
			FROM syllabus_chapters
			WHERE syllabus_chapters.class_subject_id = class_subjects.id
			  AND syllabus_chapters.weekday = class_subject_schedule_slots.weekday
			  AND (
				syllabus_chapters.scheduled_on IS NULL
				OR syllabus_chapters.scheduled_on = $3::date
			  )
			ORDER BY syllabus_chapters.sort_order
		) AS today_chapters ON true
		LEFT JOIN schools ON schools.id = classes.school_id
		WHERE classes.closed_at IS NULL
		ORDER BY classes.id, class_subjects.id, today_chapters.title
	`, userID, dashboardWeekday(day), pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return application.TeacherDashboardData{}, fmt.Errorf("lire les créneaux récurrents du professeur: %w", err)
	}
	defer recurringRows.Close()
	for recurringRows.Next() {
		var className, subjectName, schoolName, timeLabel, room, title string
		if err := recurringRows.Scan(
			&className,
			&subjectName,
			&schoolName,
			&timeLabel,
			&room,
			&title,
		); err != nil {
			return application.TeacherDashboardData{}, fmt.Errorf("lire un créneau récurrent du professeur: %w", err)
		}
		startsAt, endsAt, ok := dashboardRecurringTimes(timeLabel, day)
		if !ok {
			continue
		}
		alreadyDisplayed := false
		for _, lesson := range dashboard.Lessons {
			if lesson.ClassName == className &&
				lesson.SubjectName == subjectName &&
				lesson.Room == room &&
				lesson.Title == title &&
				lesson.StartsAt.Equal(startsAt) &&
				lesson.EndsAt.Equal(endsAt) {
				alreadyDisplayed = true
				break
			}
		}
		if alreadyDisplayed {
			continue
		}
		dashboard.Lessons = append(dashboard.Lessons, application.TeacherDashboardLesson{
			ID:          "",
			Title:       title,
			StartsAt:    startsAt,
			EndsAt:      endsAt,
			Room:        room,
			ClassName:   className,
			SubjectName: subjectName,
			SchoolName:  schoolName,
			Status:      "planned",
		})
	}
	sortDashboardLessons(dashboard.Lessons)
	return dashboard, nil
}

var dashboardSchedulePattern = regexp.MustCompile(
	`(?i)^\s*(\d{1,2})(?:h|:)(\d{2})?\s*[-–—]\s*(\d{1,2})(?:h|:)(\d{2})?\s*$`,
)

func dashboardWeekday(day time.Time) int16 {
	weekday := int(day.Weekday())
	if weekday == 0 {
		return 7
	}
	return int16(weekday)
}

func dashboardRecurringTimes(
	label string,
	day time.Time,
) (time.Time, time.Time, bool) {
	matches := dashboardSchedulePattern.FindStringSubmatch(strings.TrimSpace(label))
	if matches == nil {
		return time.Time{}, time.Time{}, false
	}
	startHour, err := strconv.Atoi(matches[1])
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	startMinute := 0
	if matches[2] != "" {
		startMinute, err = strconv.Atoi(matches[2])
		if err != nil {
			return time.Time{}, time.Time{}, false
		}
	}
	endHour, err := strconv.Atoi(matches[3])
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	endMinute := 0
	if matches[4] != "" {
		endMinute, err = strconv.Atoi(matches[4])
		if err != nil {
			return time.Time{}, time.Time{}, false
		}
	}
	location := time.FixedZone("Africa/Brazzaville", 3600)
	startsAt := time.Date(
		day.Year(),
		day.Month(),
		day.Day(),
		startHour,
		startMinute,
		0,
		0,
		location,
	)
	endsAt := time.Date(
		day.Year(),
		day.Month(),
		day.Day(),
		endHour,
		endMinute,
		0,
		0,
		location,
	)
	if startsAt.Hour() > 23 ||
		endsAt.Hour() > 23 ||
		startMinute > 59 ||
		endMinute > 59 ||
		!endsAt.After(startsAt) {
		return time.Time{}, time.Time{}, false
	}
	return startsAt, endsAt, true
}

func sortDashboardLessons(lessons []application.TeacherDashboardLesson) {
	for i := 1; i < len(lessons); i++ {
		for j := i; j > 0 &&
			lessons[j].StartsAt.Before(lessons[j-1].StartsAt); j-- {
			lessons[j], lessons[j-1] = lessons[j-1], lessons[j]
		}
	}
}

func (r *Repository) CreateTeacherClass(
	ctx context.Context,
	teacherID domaine.UserID,
	input application.TeacherClassInput,
	joinCode string,
	joinCodeHash string,
	joinCodeExpiresAt time.Time,
) (application.TeacherClassRecord, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.TeacherClassRecord{}, err
	}
	schoolUUID, err := uuidValue(input.SchoolID)
	if err != nil {
		return application.TeacherClassRecord{}, err
	}
	row, err := r.queries.CreateTeacherClass(ctx, genere.CreateTeacherClassParams{
		TeacherUserID:     teacherUUID,
		SchoolID:          schoolUUID,
		Name:              input.Name,
		Level:             input.Level,
		JoinCodeHash:      joinCodeHash,
		JoinCodeExpiresAt: pgtype.Timestamptz{Time: joinCodeExpiresAt, Valid: true},
		JoinCode:          pgtype.Text{String: joinCode, Valid: joinCode != ""},
		SubjectName:       input.Subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.TeacherClassRecord{}, application.ErrTeacherSchoolNotAssigned
	}
	if err != nil {
		return application.TeacherClassRecord{}, fmt.Errorf("créer la classe du professeur: %w", err)
	}
	classID, err := uuidString(row.ID)
	if err != nil {
		return application.TeacherClassRecord{}, fmt.Errorf("convertir l'identifiant de classe: %w", err)
	}
	return application.TeacherClassRecord{
		ID:          classID,
		Name:        row.Name,
		Level:       row.Level,
		SchoolName:  row.SchoolName,
		SubjectName: row.SubjectName,
	}, nil
}

func (r *Repository) ListRoles(ctx context.Context, id domaine.UserID) ([]domaine.Role, error) {
	dbID, err := uuidValue(id.String())
	if err != nil {
		return nil, err
	}

	row, err := r.queries.GetUserRoles(ctx, dbID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domaine.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lire les rôles utilisateur: %w", err)
	}

	roles, err := rolesFromValues(row.Roles)
	if err != nil {
		return nil, fmt.Errorf("convertir les rôles PostgreSQL: %w", err)
	}
	return roles, nil
}

func (r *Repository) AssignRole(ctx context.Context, id domaine.UserID, value domaine.Role) error {
	dbID, err := uuidValue(id.String())
	if err != nil {
		return err
	}
	role, err := domaine.ParseRole(value.String())
	if err != nil {
		return err
	}

	err = r.queries.AssignUserRole(ctx, genere.AssignUserRoleParams{
		UserID: dbID,
		Role:   genere.AccountRole(role),
	})
	if err == nil {
		return nil
	}
	if pgErr := new(pgconn.PgError); errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "user_roles_pkey":
			return domaine.ErrRoleAlreadyAssigned
		case pgErr.Code == "23503" && pgErr.ConstraintName == "user_roles_user_id_fkey":
			return domaine.ErrUserNotFound
		}
	}
	return fmt.Errorf("attribuer un rôle utilisateur: %w", err)
}

func (r *Repository) ReadPreferences(ctx context.Context, id domaine.UserID) (domaine.Preferences, error) {
	dbID, err := uuidValue(id.String())
	if err != nil {
		return domaine.Preferences{}, err
	}

	row, err := r.queries.GetStudentPreferences(ctx, dbID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaine.Preferences{}, domaine.ErrPreferencesNotFound
	}
	if err != nil {
		return domaine.Preferences{}, fmt.Errorf("lire les préférences utilisateur: %w", err)
	}

	preferences, err := preferencesFromRow(row)
	if err != nil {
		return domaine.Preferences{}, fmt.Errorf("convertir les préférences PostgreSQL: %w", err)
	}
	return preferences, nil
}

func (r *Repository) SavePreferences(ctx context.Context, preferences domaine.Preferences) error {
	userID, err := uuidValue(preferences.UserID.String())
	if err != nil {
		return err
	}
	var lastSubjectID pgtype.UUID
	if preferences.LastSubjectID != nil {
		lastSubjectID, err = uuidValue(*preferences.LastSubjectID)
		if err != nil {
			return fmt.Errorf("identifiant de matière invalide: %w", err)
		}
	}

	if err := r.queries.SaveStudentPreferences(ctx, genere.SaveStudentPreferencesParams{
		UserID:        userID,
		LastSubjectID: lastSubjectID,
		LearningStyle: []byte(preferences.LearningStyle),
	}); err != nil {
		if pgErr := new(pgconn.PgError); errors.As(err, &pgErr) &&
			pgErr.Code == "23503" && pgErr.ConstraintName == "student_preferences_user_id_fkey" {
			return domaine.ErrUserNotFound
		}
		return fmt.Errorf("enregistrer les préférences utilisateur: %w", err)
	}
	return nil
}

func (r *Repository) FindSessionByTokenHash(ctx context.Context, tokenHash string) (domaine.Session, error) {
	row, err := r.queries.GetSessionByTokenHash(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaine.Session{}, domaine.ErrSessionNotFound
	}
	if err != nil {
		return domaine.Session{}, fmt.Errorf("lire la session par empreinte: %w", err)
	}
	return sessionFromFields(row.ID, row.UserID, row.ExpiresAt, row.RevokedAt, row.CreatedAt)
}

func (r *Repository) ListSessions(ctx context.Context, id domaine.UserID) ([]domaine.Session, error) {
	dbID, err := uuidValue(id.String())
	if err != nil {
		return nil, err
	}

	rows, err := r.queries.ListUserSessions(ctx, dbID)
	if err != nil {
		return nil, fmt.Errorf("lire les sessions utilisateur: %w", err)
	}
	sessions := make([]domaine.Session, 0, len(rows))
	for _, row := range rows {
		session, err := sessionFromFields(row.ID, row.UserID, row.ExpiresAt, row.RevokedAt, row.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("convertir une session PostgreSQL: %w", err)
		}
		sessions = append(sessions, session)
	}
	return sessions, nil
}

func (r *Repository) RevokeSession(ctx context.Context, sessionID domaine.SessionID, userID domaine.UserID) error {
	dbSessionID, err := uuidValue(sessionID.String())
	if err != nil {
		return domaine.ErrInvalidSessionID
	}
	dbUserID, err := uuidValue(userID.String())
	if err != nil {
		return err
	}

	affected, err := r.queries.RevokeUserSession(ctx, genere.RevokeUserSessionParams{
		ID:     dbSessionID,
		UserID: dbUserID,
	})
	if err != nil {
		return fmt.Errorf("révoquer la session: %w", err)
	}
	if affected == 0 {
		return domaine.ErrSessionNotFound
	}
	return nil
}

func userFromRow(row genere.GetUserRow) (domaine.User, error) {
	id, err := uuidString(row.ID)
	if err != nil {
		return domaine.User{}, err
	}
	user := domaine.User{
		ID:        domaine.UserID(id),
		FirstName: row.FirstName,
		LastName:  row.LastName,
		Phone:     nullableString(row.Phone),
		Email:     nullableString(row.Email),
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
	if row.Gender.Valid {
		gender := row.Gender.String
		user.Gender = &gender
	}
	if row.BirthDate.Valid {
		birthDate := row.BirthDate.Time
		user.BirthDate = &birthDate
	}
	if row.TermsAcceptedAt.Valid {
		acceptedAt := row.TermsAcceptedAt.Time
		user.TermsAcceptedAt = &acceptedAt
	}
	if row.ProfileFileID.Valid {
		fileID := row.ProfileFileID.String()
		user.ProfileFileID = &fileID
	}
	if row.DeletedAt.Valid {
		deletedAt := row.DeletedAt.Time
		user.DeletedAt = &deletedAt
	}
	return user, nil
}

func preferencesFromRow(row genere.StudentPreference) (domaine.Preferences, error) {
	userID, err := uuidString(row.UserID)
	if err != nil {
		return domaine.Preferences{}, fmt.Errorf("UUID utilisateur invalide")
	}
	preferences := domaine.Preferences{
		UserID:        domaine.UserID(userID),
		LearningStyle: append([]byte(nil), row.LearningStyle...),
		UpdatedAt:     row.UpdatedAt.Time,
	}
	if row.LastSubjectID.Valid {
		subjectID, err := uuidString(row.LastSubjectID)
		if err != nil {
			return domaine.Preferences{}, fmt.Errorf("UUID de matière invalide")
		}
		preferences.LastSubjectID = &subjectID
	}
	return preferences, nil
}

func rolesFromValues(values []string) ([]domaine.Role, error) {
	roles := make([]domaine.Role, 0, len(values))
	for _, value := range values {
		role, err := domaine.ParseRole(value)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, nil
}

func sessionFromFields(id, userID pgtype.UUID, expiresAt, revokedAt, createdAt pgtype.Timestamptz) (domaine.Session, error) {
	sessionID, err := uuidString(id)
	if err != nil {
		return domaine.Session{}, err
	}
	ownerID, err := uuidString(userID)
	if err != nil {
		return domaine.Session{}, err
	}

	session := domaine.Session{
		ID:        domaine.SessionID(sessionID),
		UserID:    domaine.UserID(ownerID),
		ExpiresAt: expiresAt.Time,
		CreatedAt: createdAt.Time,
	}
	if revokedAt.Valid {
		value := revokedAt.Time
		session.RevokedAt = &value
	}
	return session, nil
}

func uuidValue(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil || !id.Valid {
		return pgtype.UUID{}, domaine.ErrInvalidUserID
	}
	return id, nil
}

func uuidString(value pgtype.UUID) (string, error) {
	if !value.Valid {
		return "", fmt.Errorf("UUID PostgreSQL NULL inattendu")
	}
	return value.String(), nil
}

func nullableString(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}
