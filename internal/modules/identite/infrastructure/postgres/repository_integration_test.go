package postgres

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	identitehttp "github.com/amarie/likomi-one-backend/internal/modules/identite/transport/http"
)

func TestRepositoryPostgreSQL(t *testing.T) {
	databaseURL := os.Getenv("IDENTITE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("IDENTITE_TEST_DATABASE_URL absent; test PostgreSQL isolé non exécuté")
	}

	adminConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("analyser IDENTITE_TEST_DATABASE_URL: %v", err)
	}
	databaseName := strings.ToLower(adminConfig.ConnConfig.Database)
	if databaseName != "test" && !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("base refusée par sécurité: son nom doit être test ou finir par _test, reçu %q", adminConfig.ConnConfig.Database)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	adminPool, err := pgxpool.NewWithConfig(ctx, adminConfig)
	if err != nil {
		t.Fatalf("créer le pool de test: %v", err)
	}
	defer adminPool.Close()
	if err := adminPool.Ping(ctx); err != nil {
		t.Fatalf("vérifier la base PostgreSQL de test: %v", err)
	}
	var connectedDatabase string
	if err := adminPool.QueryRow(ctx, `SELECT current_database()`).Scan(&connectedDatabase); err != nil {
		t.Fatalf("vérifier l'identité de la base connectée: %v", err)
	}
	if strings.ToLower(connectedDatabase) != databaseName {
		t.Fatalf("base connectée %q différente de la base de test déclarée %q", connectedDatabase, databaseName)
	}

	schema := testSchemaName(t)
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatalf("créer le schéma isolé: %v", err)
	}
	defer func() {
		if _, err := adminPool.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Errorf("supprimer le schéma de test isolé: %v", err)
		}
	}()

	testConfig := adminConfig.Copy()
	if testConfig.ConnConfig.RuntimeParams == nil {
		testConfig.ConnConfig.RuntimeParams = make(map[string]string)
	}
	testConfig.ConnConfig.RuntimeParams["search_path"] = schema
	testPool, err := pgxpool.NewWithConfig(ctx, testConfig)
	if err != nil {
		t.Fatalf("créer le pool limité au schéma de test: %v", err)
	}
	defer testPool.Close()
	migrationURL, err := databaseURLForSchema(databaseURL, schema)
	if err != nil {
		t.Fatalf("préparer l'URL Goose du schéma isolé: %v", err)
	}
	if err := applyIdentityMigrations(ctx, migrationURL); err != nil {
		t.Fatalf("appliquer les migrations Goose dans le schéma isolé: %v", err)
	}

	repository, err := NewRepository(testPool)
	if err != nil {
		t.Fatalf("NewRepository() erreur inattendue: %v", err)
	}
	createdUser := domaine.User{
		FirstName: "Élève",
		LastName:  "Test",
		Phone:     stringPointer("+242060000007"),
		Gender:    stringPointer("female"),
	}
	createdBirthDate := time.Date(2010, 5, 6, 0, 0, 0, 0, time.UTC)
	createdUser.BirthDate = &createdBirthDate
	acceptedAt := time.Now().UTC()
	createdUser.TermsAcceptedAt = &acceptedAt
	const studentJoinTokenHash = "a1b2c3d4e5f60718293a4b5c6d7e8f90112233445566778899aabbccddeeff00"
	const studentSessionTokenHash = "c1b2c3d4e5f60718293a4b5c6d7e8f90112233445566778899aabbccddeeff00"
	studentSessionExpiresAt := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Microsecond)
	createdUserID, createdAt, _, err := repository.CreateStudentAccount(
		ctx,
		createdUser,
		studentJoinTokenHash,
		time.Now().UTC().Add(15*time.Minute),
		studentSessionTokenHash,
		studentSessionExpiresAt,
	)
	if err != nil {
		t.Fatalf("CreateStudentAccount() erreur inattendue: %v", err)
	}
	verifyReminderSyncFoundation(t, ctx, repository, createdUserID)
	otp := application.LoginCode{
		UserID:    createdUserID.String(),
		Contact:   *createdUser.Phone,
		CodeHash:  strings.Repeat("a", 64),
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}
	otpID, err := repository.CreateLoginCode(ctx, otp)
	if err != nil || otpID == "" {
		t.Fatalf("CreateLoginCode() erreur=%v id=%q", err, otpID)
	}
	if _, err := repository.CreateLoginCode(ctx, otp); !errors.Is(err, application.ErrLoginCodeRateLimited) {
		t.Fatalf("la demande répétée devait être limitée: %v", err)
	}
	for attempt := 0; attempt < 5; attempt++ {
		if updated, err := repository.IncrementLoginCodeAttempts(ctx, otpID, 5); err != nil || !updated {
			t.Fatalf("incrément OTP %d: updated=%v erreur=%v", attempt+1, updated, err)
		}
	}
	if updated, err := repository.IncrementLoginCodeAttempts(ctx, otpID, 5); err != nil || updated {
		t.Fatalf("le sixième essai OTP devait être bloqué: updated=%v erreur=%v", updated, err)
	}
	if consumed, err := repository.ConsumeLoginCode(ctx, otpID); err != nil || !consumed {
		t.Fatalf("la consommation OTP devait réussir: consumed=%v erreur=%v", consumed, err)
	}
	if consumed, err := repository.ConsumeLoginCode(ctx, otpID); err != nil || consumed {
		t.Fatalf("un OTP consommé ne doit pas être réutilisé: consumed=%v erreur=%v", consumed, err)
	}

	concurrentContact := "+242069611047"
	concurrentOTP := otp
	concurrentOTP.Contact = concurrentContact
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for attempt := 0; attempt < 2; attempt++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := repository.CreateLoginCode(ctx, concurrentOTP)
			results <- err
		}()
	}
	wait.Wait()
	close(results)
	successes, limited := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, application.ErrLoginCodeRateLimited):
			limited++
		default:
			t.Fatalf("demande OTP concurrente inattendue: %v", err)
		}
	}
	if successes != 1 || limited != 1 {
		t.Fatalf("résultats concurrents OTP: succès=%d limitées=%d", successes, limited)
	}
	persistedUser, err := repository.ReadUser(ctx, createdUserID)
	if err != nil || persistedUser.FirstName != createdUser.FirstName || persistedUser.Phone == nil || *persistedUser.Phone != *createdUser.Phone {
		t.Fatalf("compte élève persistant inattendu: %+v, erreur=%v", persistedUser, err)
	}
	if persistedUser.Gender == nil || *persistedUser.Gender != "female" {
		t.Fatalf("sexe élève non persistant: %+v", persistedUser.Gender)
	}
	if persistedUser.TermsAcceptedAt == nil || createdAt.IsZero() {
		t.Fatal("le compte doit avoir son horodatage d'acceptation et de création")
	}
	studentSession, err := repository.FindSessionByTokenHash(ctx, studentSessionTokenHash)
	if err != nil || studentSession.UserID != createdUserID ||
		!studentSession.ExpiresAt.Equal(studentSessionExpiresAt) {
		t.Fatalf("session élève non persistée à l'inscription: %+v, erreur=%v", studentSession, err)
	}
	createdRoles, err := repository.ListRoles(ctx, createdUserID)
	if err != nil || len(createdRoles) != 1 || createdRoles[0] != domaine.RoleStudent {
		t.Fatalf("rôle de compte créé = %v, erreur=%v", createdRoles, err)
	}
	profileWithoutClass, err := repository.ReadStudentNotebook(ctx, createdUserID)
	if err != nil ||
		profileWithoutClass.Profile.FirstName != createdUser.FirstName ||
		profileWithoutClass.Profile.LastName != createdUser.LastName ||
		profileWithoutClass.Profile.Phone == "" ||
		profileWithoutClass.Profile.BirthDate != "2010-05-06" ||
		profileWithoutClass.ClassName != "" ||
		len(profileWithoutClass.Subjects) != 0 {
		t.Fatalf("profil élève sans classe inattendu: %+v, erreur=%v", profileWithoutClass, err)
	}
	const notebookClassID = "10111111-1111-4111-8111-111111111111"
	const notebookSchoolID = "10333333-3333-4333-8333-333333333333"
	const notebookSubjectID = "10222222-2222-4222-8222-222222222222"
	if _, err := testPool.Exec(ctx, `
		INSERT INTO schools (id, name)
		VALUES ($1, 'Lycée test')`,
		notebookSchoolID); err != nil {
		t.Fatalf("créer l'établissement du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO classes (id, school_id, created_by, name, level, join_code_hash)
		VALUES ($1, $2, $3, '3e B', '3e', 'notebook-test-code-hash')`,
		notebookClassID, notebookSchoolID, createdUserID.String()); err != nil {
		t.Fatalf("créer la classe du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO class_memberships (class_id, student_user_id, status)
		VALUES ($1, $2, 'active')`,
		notebookClassID, createdUserID.String()); err != nil {
		t.Fatalf("rattacher l'élève de test à sa classe: %v", err)
	}
	const secondNotebookClassID = "11111111-1111-4111-8111-111111111111"
	const secondNotebookSubjectID = "11222222-2222-4222-8222-222222222222"
	if _, err := testPool.Exec(ctx, `
		INSERT INTO classes (id, school_id, created_by, name, level, join_code_hash)
		VALUES ($1, $2, $3, '4e A', '4e', 'second-notebook-test-code-hash')`,
		secondNotebookClassID, notebookSchoolID, createdUserID.String()); err != nil {
		t.Fatalf("créer la seconde classe du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO class_memberships (class_id, student_user_id, status, requested_at)
		VALUES ($1, $2, 'active', now() + interval '1 minute')`,
		secondNotebookClassID, createdUserID.String()); err != nil {
		t.Fatalf("rattacher l'élève à sa seconde classe de test: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO class_subjects (id, class_id, teacher_user_id, name)
		VALUES ($1, $2, $3, 'Mathématiques')`,
		notebookSubjectID, notebookClassID, createdUserID.String()); err != nil {
		t.Fatalf("créer la matière du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO class_subjects (id, class_id, teacher_user_id, name)
		VALUES ($1, $2, $3, 'Anglais')`,
		secondNotebookSubjectID, secondNotebookClassID, createdUserID.String()); err != nil {
		t.Fatalf("créer la matière de la seconde classe du cahier élève: %v", err)
	}
	const notebookChapterID = "10555555-5555-4555-8555-555555555555"
	const notebookPartID = "10666666-6666-4666-8666-666666666666"
	const notebookCourseID = "10999999-9999-4999-8999-999999999999"
	const notebookAttachmentID = "10999999-9999-4999-8999-111111111111"
	const notebookAttachmentFileID = "10999999-9999-4999-8999-222222222222"
	if _, err := testPool.Exec(ctx, `
			INSERT INTO syllabus_chapters (
				id, class_subject_id, title, sort_order, weekday, scheduled_on
			)
			VALUES ($1, $2, 'Fonctions affines', 0, 7, '2026-11-22')`,
		notebookChapterID, notebookSubjectID); err != nil {
		t.Fatalf("créer le chapitre du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
			INSERT INTO syllabus_parts (id, chapter_id, title, sort_order, is_completed, completed_on)
			VALUES ($1, $2, 'Définition', 0, true, '2026-11-20')`,
		notebookPartID, notebookChapterID); err != nil {
		t.Fatalf("créer le sous-chapitre du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO sac_documents (id, owner_user_id, title, kind, content, summary)
		VALUES ($1, $2, 'Cours sur les fonctions affines', 'cours', $3, $4)`,
		notebookCourseID,
		createdUserID.String(),
		"Une fonction affine s'écrit f(x) = ax + b.",
		"Forme f(x) = ax + b."); err != nil {
		t.Fatalf("créer le cours du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO syllabus_chapter_documents (chapter_id, document_id, sort_order)
		VALUES ($1, $2, 0)`,
		notebookChapterID, notebookCourseID); err != nil {
		t.Fatalf("attacher le cours au chapitre du cahier élève: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO files (
			id, owner_user_id, storage_bucket, storage_key, original_name, mime_type, size_bytes
		)
		VALUES ($1, $2, 'sac', 'teachers/test/images.jpeg', 'images.jpeg', 'image/jpeg', 1234)`,
		notebookAttachmentFileID, createdUserID.String()); err != nil {
		t.Fatalf("créer le fichier associé au chapitre: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO sac_documents (id, owner_user_id, title, kind, file_id)
		VALUES ($1, $2, 'Image de révision', 'cours', $3)`,
		notebookAttachmentID, createdUserID.String(), notebookAttachmentFileID); err != nil {
		t.Fatalf("créer le document associé au chapitre: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO syllabus_chapter_documents (chapter_id, document_id, sort_order)
		VALUES ($1, $2, 1)`,
		notebookChapterID, notebookAttachmentID); err != nil {
		t.Fatalf("attacher le fichier au chapitre: %v", err)
	}
	const overdueChapterID = "10777777-7777-4777-8777-777777777777"
	const overduePartID = "10888888-8888-4888-8888-888888888888"
	if _, err := testPool.Exec(ctx, `
		INSERT INTO syllabus_chapters (
			id, class_subject_id, title, sort_order, weekday, scheduled_on
		)
		VALUES ($1, $2, 'Logarithme', 1, 7, '2026-11-15')`,
		overdueChapterID, notebookSubjectID); err != nil {
		t.Fatalf("créer le chapitre en retard: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO syllabus_parts (id, chapter_id, title, sort_order)
		VALUES ($1, $2, '1.3 Remarque', 0)`,
		overduePartID, overdueChapterID); err != nil {
		t.Fatalf("créer le sous-chapitre en retard: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO class_subject_schedule_slots (
			class_subject_id, weekday, time_label, room
		)
		VALUES ($1, 7, '8h – 10h', 'B12')`,
		notebookSubjectID); err != nil {
		t.Fatalf("créer le créneau récurrent du tableau de bord: %v", err)
	}
	const todayLessonID = "10444444-4444-4444-8444-444444444444"
	today := time.Date(2026, 11, 22, 0, 0, 0, 0, time.FixedZone("Africa/Brazzaville", 3600))
	if _, err := testPool.Exec(ctx, `
		INSERT INTO lessons (
			id, class_subject_id, created_by, title, starts_at, ends_at, room, status
		)
		VALUES ($1, $2, $3, 'Fonctions affines', $4, $5, 'B12', 'planned')`,
		todayLessonID,
		notebookSubjectID,
		createdUserID.String(),
		today.Add(8*time.Hour),
		today.Add(10*time.Hour)); err != nil {
		t.Fatalf("créer le cours du jour élève: %v", err)
	}
	notebook, err := repository.ReadStudentNotebook(ctx, createdUserID)
	var mathSubject, englishSubject *application.StudentNotebookSubject
	for index := range notebook.Subjects {
		subject := &notebook.Subjects[index]
		switch subject.ID {
		case notebookSubjectID:
			mathSubject = subject
		case secondNotebookSubjectID:
			englishSubject = subject
		}
	}
	if err != nil || notebook.ClassName != "4e A" ||
		notebook.ClassLevel != "4e" ||
		notebook.SchoolName != "Lycée test" ||
		notebook.Access != application.StudentNotebookAccessFull ||
		len(notebook.Classes) != 2 ||
		notebook.Classes[0].ID != secondNotebookClassID ||
		notebook.Classes[0].Access != application.StudentNotebookAccessFull ||
		notebook.Classes[1].ID != notebookClassID ||
		len(notebook.Subjects) != 2 ||
		mathSubject == nil || mathSubject.ClassID != notebookClassID ||
		mathSubject.ClassName != "3e B" || mathSubject.Name != "Mathématiques" ||
		len(mathSubject.Chapters) != 2 ||
		mathSubject.Chapters[0].ID != notebookChapterID ||
		mathSubject.Chapters[0].Title != "Fonctions affines" ||
		mathSubject.Chapters[0].Weekday == nil ||
		*mathSubject.Chapters[0].Weekday != 7 ||
		mathSubject.Chapters[0].ScheduledOn == nil ||
		mathSubject.Chapters[0].ScheduledOn.Format("2006-01-02") != "2026-11-22" ||
		len(mathSubject.Chapters[0].Subchapters) != 1 ||
		mathSubject.Chapters[0].Subchapters[0] != "Définition" ||
		len(mathSubject.Chapters[0].CompletedSubchapters) != 1 ||
		mathSubject.Chapters[0].CompletedSubchapters[0] != "Définition" ||
		mathSubject.Chapters[0].CompletedSubchapterDates["Définition"].Format("2006-01-02") != "2026-11-20" ||
		len(mathSubject.Chapters[0].Courses) != 1 ||
		mathSubject.Chapters[0].Courses[0].ID != notebookCourseID ||
		mathSubject.Chapters[0].Courses[0].Summary != "Forme f(x) = ax + b." ||
		len(mathSubject.Chapters[0].Documents) != 1 ||
		mathSubject.Chapters[0].Documents[0].ID != notebookAttachmentID ||
		mathSubject.Chapters[0].Documents[0].Title != "Image de révision" ||
		mathSubject.Chapters[0].Documents[0].FileName != "images.jpeg" ||
		mathSubject.Chapters[0].Documents[0].MimeType != "image/jpeg" ||
		mathSubject.Chapters[1].Title != "Logarithme" ||
		mathSubject.Chapters[1].ScheduledOn == nil ||
		mathSubject.Chapters[1].ScheduledOn.Format("2006-01-02") != "2026-11-15" ||
		englishSubject == nil || englishSubject.ClassID != secondNotebookClassID ||
		englishSubject.ClassName != "4e A" || englishSubject.Name != "Anglais" ||
		len(englishSubject.Chapters) != 0 {
		t.Fatalf("cahier élève actif inattendu: %+v, erreur=%v", notebook, err)
	}
	fileReference, err := repository.GetStudentChapterDocumentFile(
		ctx,
		createdUserID,
		notebookChapterID,
		notebookAttachmentID,
	)
	if err != nil ||
		fileReference.Bucket != "sac" ||
		fileReference.Key != "teachers/test/images.jpeg" {
		t.Fatalf("fichier de chapitre non autorisé correctement lu: %+v, erreur=%v", fileReference, err)
	}
	if _, err := repository.GetStudentChapterDocumentFile(
		ctx,
		createdUserID,
		overdueChapterID,
		notebookAttachmentID,
	); !errors.Is(err, application.ErrSacDocumentNotFound) {
		t.Fatalf("document accessible depuis un autre chapitre: erreur=%v", err)
	}
	studentToday, err := repository.ReadStudentTodayLessons(ctx, createdUserID, today)
	studentLessons := studentToday.Lessons
	if err != nil || len(studentLessons) != 1 ||
		studentLessons[0].ID != todayLessonID ||
		studentLessons[0].Title != "Fonctions affines" ||
		studentLessons[0].StartsAt.Hour() != 8 ||
		studentLessons[0].ClassName != "3e B" ||
		studentLessons[0].SubjectName != "Mathématiques" ||
		studentLessons[0].SchoolName != "Lycée test" ||
		studentLessons[0].Room != "B12" {
		t.Fatalf("cours du jour élève inattendus: %+v, erreur=%v", studentLessons, err)
	}
	if len(studentToday.SyllabusItems) != 2 ||
		studentToday.SyllabusItems[0].ID != notebookChapterID ||
		studentToday.SyllabusItems[0].Overdue ||
		studentToday.SyllabusItems[0].CompletedSubtitlesOn["Définition"].Format("2006-01-02") != "2026-11-20" ||
		studentToday.SyllabusItems[1].ID != overdueChapterID ||
		!studentToday.SyllabusItems[1].Overdue ||
		studentToday.SyllabusItems[1].ScheduledOn.Format("2006-01-02") != "2026-11-15" ||
		len(studentToday.SyllabusItems[1].Subtitles) != 1 ||
		studentToday.SyllabusItems[1].Subtitles[0] != "1.3 Remarque" {
		t.Fatalf("chapitres du jour et en retard de l'élève inattendus: %+v", studentToday.SyllabusItems)
	}
	if _, err := testPool.Exec(ctx, `
		UPDATE class_memberships
		SET status = 'pending'
		WHERE class_id = $1 AND student_user_id = $2`,
		notebookClassID, createdUserID.String()); err != nil {
		t.Fatalf("rendre l'adhésion de l'élève en attente: %v", err)
	}
	pendingStudentToday, err := repository.ReadStudentTodayLessons(ctx, createdUserID, today)
	pendingNotebook, notebookErr := repository.ReadStudentNotebook(ctx, createdUserID)
	if _, restoreErr := testPool.Exec(ctx, `
		UPDATE class_memberships
		SET status = 'active'
		WHERE class_id = $1 AND student_user_id = $2`,
		notebookClassID, createdUserID.String()); restoreErr != nil {
		t.Fatalf("rétablir l'adhésion active de l'élève: %v", restoreErr)
	}
	if err != nil || len(pendingStudentToday.Lessons) != 0 ||
		len(pendingStudentToday.SyllabusItems) != 0 {
		t.Fatalf("données de la classe pending visibles dans le tableau élève: %+v, erreur=%v",
			pendingStudentToday.SyllabusItems, err)
	}
	if notebookErr != nil ||
		pendingNotebook.Access != application.StudentNotebookAccessFull ||
		pendingNotebook.ClassName != "4e A" ||
		len(pendingNotebook.Classes) != 1 ||
		pendingNotebook.Classes[0].ID != secondNotebookClassID ||
		len(pendingNotebook.Subjects) != 1 ||
		pendingNotebook.Subjects[0].ID != secondNotebookSubjectID {
		t.Fatalf("données de la classe pending visibles dans le cahier élève: %+v, erreur=%v",
			pendingNotebook, notebookErr)
	}
	teacherDashboard, err := repository.ReadTeacherDashboard(ctx, createdUserID, today)
	if err != nil || len(teacherDashboard.Lessons) != 1 ||
		teacherDashboard.Lessons[0].ID != studentLessons[0].ID ||
		!teacherDashboard.Lessons[0].StartsAt.Equal(studentLessons[0].StartsAt) ||
		!teacherDashboard.Lessons[0].EndsAt.Equal(studentLessons[0].EndsAt) ||
		teacherDashboard.Lessons[0].Title != studentLessons[0].Title ||
		teacherDashboard.Lessons[0].Room != studentLessons[0].Room ||
		teacherDashboard.Lessons[0].ClassName != studentLessons[0].ClassName ||
		teacherDashboard.Lessons[0].SubjectName != studentLessons[0].SubjectName ||
		teacherDashboard.Lessons[0].SchoolName != studentLessons[0].SchoolName {
		t.Fatalf(
			"les cours du tableau prof et de l'élève doivent correspondre: prof=%+v élève=%+v erreur=%v",
			teacherDashboard.Lessons,
			studentLessons,
			err,
		)
	}
	if len(teacherDashboard.SyllabusItems) != 2 ||
		teacherDashboard.SyllabusItems[0].ID != notebookChapterID ||
		teacherDashboard.SyllabusItems[0].Overdue ||
		teacherDashboard.SyllabusItems[0].ScheduledOn.Format("2006-01-02") != "2026-11-22" ||
		teacherDashboard.SyllabusItems[1].ID != overdueChapterID ||
		!teacherDashboard.SyllabusItems[1].Overdue ||
		teacherDashboard.SyllabusItems[1].ScheduledOn.Format("2006-01-02") != "2026-11-15" ||
		len(teacherDashboard.SyllabusItems[1].Subtitles) != 1 ||
		teacherDashboard.SyllabusItems[1].Subtitles[0] != "1.3 Remarque" {
		t.Fatalf("chapitres du jour et en retard inattendus: %+v", teacherDashboard.SyllabusItems)
	}
	if _, _, _, err := repository.CreateStudentAccount(
		ctx,
		createdUser,
		"b1b2c3d4e5f60718293a4b5c6d7e8f90112233445566778899aabbccddeeff00",
		time.Now().UTC().Add(15*time.Minute),
		"d1b2c3d4e5f60718293a4b5c6d7e8f90112233445566778899aabbccddeeff00",
		time.Now().UTC().Add(7*24*time.Hour),
	); !errors.Is(err, application.ErrAccountContactConflict) {
		t.Fatalf("coordonnée dupliquée: erreur=%v, attendu ErrAccountContactConflict", err)
	}

	var teacherSchoolID string
	if err := testPool.QueryRow(ctx, `INSERT INTO schools (name) VALUES ('Établissement test') RETURNING id`).Scan(&teacherSchoolID); err != nil {
		t.Fatalf("créer l'établissement de test: %v", err)
	}
	const teacherCode = "ABCD-EFGH"
	teacherCodeHash, err := domaine.HashTeacherCode(teacherCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO teacher_registration_codes (code_hash, school_id, expires_at)
		VALUES ($1, $2, $3)`, teacherCodeHash, teacherSchoolID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("créer le code professeur de test: %v", err)
	}
	teacherBirthDate := time.Date(1980, 5, 6, 0, 0, 0, 0, time.UTC)
	teacherAcceptedAt := time.Now().UTC()
	teacher := domaine.User{
		FirstName:       "Professeur",
		LastName:        "Test",
		Phone:           stringPointer("+242060000008"),
		BirthDate:       &teacherBirthDate,
		TermsAcceptedAt: &teacherAcceptedAt,
	}
	const teacherTokenHash = "7f8607b01f1a66e07ab3e11d5015356d75e4c63711110cc9668a0d4f4691df18"
	teacherExpiresAt := teacherAcceptedAt.Add(7 * 24 * time.Hour)
	teacherID, persistedSchoolID, persistedSchoolName, _, err := repository.CreateTeacherAccount(
		ctx, teacher, teacherCodeHash, teacherTokenHash, teacherExpiresAt,
	)
	if err != nil {
		t.Fatalf("CreateTeacherAccount() erreur inattendue: %v", err)
	}
	if persistedSchoolID != teacherSchoolID || persistedSchoolName != "Établissement test" {
		t.Fatalf("établissement du professeur = %s %q, attendu %s %q",
			persistedSchoolID, persistedSchoolName, teacherSchoolID, "Établissement test")
	}
	teacherRoles, err := repository.ListRoles(ctx, teacherID)
	if err != nil || len(teacherRoles) != 1 || teacherRoles[0] != domaine.RoleTeacher {
		t.Fatalf("rôle professeur = %v, erreur=%v", teacherRoles, err)
	}
	joinStudentAcceptedAt := time.Now().UTC()
	joinStudent := domaine.User{
		FirstName:       "Élève",
		LastName:        "En attente",
		Phone:           stringPointer("+242060000010"),
		TermsAcceptedAt: &joinStudentAcceptedAt,
	}
	const approvalJoinTokenHash = "e1b2c3d4e5f60718293a4b5c6d7e8f90112233445566778899aabbccddeeff00"
	const approvalSessionTokenHash = "f1b2c3d4e5f60718293a4b5c6d7e8f90112233445566778899aabbccddeeff00"
	joinStudentID, _, _, err := repository.CreateStudentAccount(
		ctx,
		joinStudent,
		approvalJoinTokenHash,
		joinStudentAcceptedAt.Add(15*time.Minute),
		approvalSessionTokenHash,
		joinStudentAcceptedAt.Add(7*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("créer l'élève demandant l'accès: %v", err)
	}
	const approvalClassID = "50111111-1111-4111-8111-111111111111"
	const approvalClassCode = "Q2W3-E4R5"
	approvalClassCodeHash, err := domaine.HashClassJoinCode(approvalClassCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO classes (id, school_id, created_by, name, level, join_code_hash, capacity)
		VALUES ($1, $2, $3, 'Classe à approuver', '3e', $4, 1)`,
		approvalClassID, teacherSchoolID, teacherID.String(), approvalClassCodeHash); err != nil {
		t.Fatalf("créer la classe à approbation: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO class_teachers (class_id, teacher_user_id) VALUES ($1, $2)`,
		approvalClassID, teacherID.String()); err != nil {
		t.Fatalf("rattacher le professeur à la classe à approbation: %v", err)
	}
	joinOutcome, err := repository.JoinClassWithSession(ctx, joinStudentID, approvalClassCodeHash)
	if err != nil || joinOutcome.Status != application.ClassMembershipPending {
		t.Fatalf("demande de rattachement = %+v, erreur=%v", joinOutcome, err)
	}
	memberships, err := repository.ListStudentClassMemberships(ctx, joinStudentID)
	if err != nil || len(memberships) != 1 ||
		memberships[0].ClassID != approvalClassID ||
		memberships[0].Status != application.ClassMembershipPending {
		t.Fatalf("statut d'adhésion en attente = %+v, erreur=%v", memberships, err)
	}
	pendingNotebook, err = repository.ReadStudentNotebook(ctx, joinStudentID)
	if err != nil ||
		pendingNotebook.Access != application.StudentNotebookAccessAwaitingTeacher ||
		pendingNotebook.ClassName != "" ||
		pendingNotebook.ClassLevel != "" ||
		pendingNotebook.SchoolName != "" ||
		len(pendingNotebook.Classes) != 0 ||
		len(pendingNotebook.Subjects) != 0 {
		t.Fatalf("une adhésion pending ne doit exposer aucune donnée de classe: %+v, erreur=%v",
			pendingNotebook, err)
	}
	joinRequests, err := repository.ListClassJoinRequests(ctx, teacherID, approvalClassID)
	if err != nil || len(joinRequests) != 1 ||
		joinRequests[0].StudentID != joinStudentID.String() {
		t.Fatalf("demande visible au professeur = %+v, erreur=%v", joinRequests, err)
	}
	activeStudents, err := repository.ReadClassStudents(ctx, teacherID, approvalClassID)
	if err != nil || len(activeStudents) != 0 {
		t.Fatalf("l'élève pending ne doit pas être dans la liste des élèves: %+v, erreur=%v", activeStudents, err)
	}
	if err := repository.DecideClassJoinRequest(
		ctx, teacherID, approvalClassID, joinStudentID.String(), application.ClassMembershipActive,
	); err != nil {
		t.Fatalf("le professeur doit pouvoir approuver la demande: %v", err)
	}
	memberships, err = repository.ListStudentClassMemberships(ctx, joinStudentID)
	if err != nil || len(memberships) != 1 ||
		memberships[0].ClassID != approvalClassID ||
		memberships[0].Status != application.ClassMembershipActive {
		t.Fatalf("statut d'adhésion après approbation = %+v, erreur=%v", memberships, err)
	}
	approvedNotebook, err := repository.ReadStudentNotebook(ctx, joinStudentID)
	if err != nil ||
		approvedNotebook.Access != application.StudentNotebookAccessFull ||
		approvedNotebook.ClassName != "Classe à approuver" ||
		len(approvedNotebook.Classes) != 1 ||
		len(approvedNotebook.Subjects) != 0 {
		t.Fatalf("l'approbation doit ouvrir l'accès à la classe: %+v, erreur=%v",
			approvedNotebook, err)
	}
	activeStudents, err = repository.ReadClassStudents(ctx, teacherID, approvalClassID)
	if err != nil || len(activeStudents) != 1 ||
		activeStudents[0].ID != joinStudentID.String() {
		t.Fatalf("l'élève approuvé doit accéder à la classe: %+v, erreur=%v", activeStudents, err)
	}
	var approvedStatus string
	if err := testPool.QueryRow(ctx, `
		SELECT status::text FROM class_memberships
		WHERE class_id = $1 AND student_user_id = $2`,
		approvalClassID, joinStudentID.String()).Scan(&approvedStatus); err != nil || approvedStatus != application.ClassMembershipActive {
		t.Fatalf("statut après approbation = %q, erreur=%v", approvedStatus, err)
	}
	const sharingClassID = "51111111-1111-4111-8111-111111111111"
	const sharingSubjectID = "52222222-2222-4222-8222-222222222222"
	const sharingOtherClassID = "53333333-3333-4333-8333-333333333333"
	const sharingOtherSubjectID = "54444444-4444-4444-8444-444444444444"
	for _, classID := range []string{sharingClassID, sharingOtherClassID} {
		if _, err := testPool.Exec(ctx, `
			INSERT INTO classes (id, created_by, name, level, join_code_hash)
			VALUES ($1, $2, 'Classe de partage', '3e', $3)`,
			classID, teacherID.String(), classID+"-code"); err != nil {
			t.Fatalf("créer la classe de partage %s: %v", classID, err)
		}
		if _, err := testPool.Exec(ctx, `
			INSERT INTO class_teachers (class_id, teacher_user_id) VALUES ($1, $2)`,
			classID, teacherID.String()); err != nil {
			t.Fatalf("rattacher le professeur à la classe %s: %v", classID, err)
		}
	}
	for _, subject := range []struct {
		id      string
		classID string
	}{
		{id: sharingSubjectID, classID: sharingClassID},
		{id: sharingOtherSubjectID, classID: sharingOtherClassID},
	} {
		if _, err := testPool.Exec(ctx, `
			INSERT INTO class_subjects (id, class_id, name) VALUES ($1, $2, 'Mathématiques')`,
			subject.id, subject.classID); err != nil {
			t.Fatalf("créer la matière %s: %v", subject.id, err)
		}
	}
	defaultSharingSettings, err := repository.ReadTeacherClassDocumentSharingSettings(
		ctx, teacherID, sharingClassID,
	)
	if err != nil || defaultSharingSettings.SubjectID != nil ||
		defaultSharingSettings.Message != "" ||
		!defaultSharingSettings.TargetStudents || defaultSharingSettings.TargetParents ||
		defaultSharingSettings.DurationHours == nil ||
		*defaultSharingSettings.DurationHours != 24 {
		t.Fatalf("préférences de partage par défaut inattendues: %+v erreur=%v",
			defaultSharingSettings, err)
	}
	shareSettings := application.TeacherClassDocumentSharingSettings{
		SubjectID:      stringPointer(sharingSubjectID),
		Message:        "À lire avant le cours.",
		TargetStudents: true,
		TargetParents:  true,
		DurationHours:  intPointer(48),
	}
	if err := repository.SaveTeacherClassDocumentSharingSettings(
		ctx, teacherID, sharingClassID, shareSettings,
	); err != nil {
		t.Fatalf("enregistrer les préférences de partage: %v", err)
	}
	persistedSharingSettings, err := repository.ReadTeacherClassDocumentSharingSettings(
		ctx, teacherID, sharingClassID,
	)
	if err != nil || persistedSharingSettings.SubjectID == nil ||
		*persistedSharingSettings.SubjectID != sharingSubjectID ||
		persistedSharingSettings.Message != "À lire avant le cours." ||
		!persistedSharingSettings.TargetStudents || !persistedSharingSettings.TargetParents ||
		persistedSharingSettings.DurationHours == nil ||
		*persistedSharingSettings.DurationHours != 48 {
		t.Fatalf("préférences de partage persistées inattendues: %+v erreur=%v",
			persistedSharingSettings, err)
	}
	shareSettings.DurationHours = nil
	if err := repository.SaveTeacherClassDocumentSharingSettings(
		ctx, teacherID, sharingClassID, shareSettings,
	); err != nil {
		t.Fatalf("enregistrer une durée indéterminée: %v", err)
	}
	persistedSharingSettings, err = repository.ReadTeacherClassDocumentSharingSettings(
		ctx, teacherID, sharingClassID,
	)
	if err != nil || persistedSharingSettings.DurationHours != nil {
		t.Fatalf("durée indéterminée non persistée: %+v erreur=%v",
			persistedSharingSettings, err)
	}
	if err := repository.SaveTeacherClassDocumentSharingSettings(ctx, teacherID, sharingClassID,
		application.TeacherClassDocumentSharingSettings{
			TargetStudents: true,
			DurationHours:  intPointer(24),
			SubjectID:      stringPointer(sharingOtherSubjectID),
		}); !errors.Is(err, application.ErrInvalidDocumentSharingSettings) {
		t.Fatalf("matière d'une autre classe acceptée: %v", err)
	}
	if _, err := repository.ReadTeacherClassDocumentSharingSettings(
		ctx, createdUserID, sharingClassID,
	); !errors.Is(err, application.ErrAgendaClassNotAssigned) {
		t.Fatalf("lecture par un utilisateur non rattaché acceptée: %v", err)
	}
	var linkedTeacherID string
	if err := testPool.QueryRow(ctx, `
		SELECT teacher_user_id FROM school_teachers WHERE school_id = $1 AND teacher_user_id = $2`,
		teacherSchoolID, teacherID.String()).Scan(&linkedTeacherID); err != nil || linkedTeacherID != teacherID.String() {
		t.Fatalf("rattachement à l'établissement absent: teacher=%s erreur=%v", linkedTeacherID, err)
	}
	var additionalSchoolID string
	if err := testPool.QueryRow(ctx, `INSERT INTO schools (name) VALUES ('Collège test') RETURNING id`).Scan(&additionalSchoolID); err != nil {
		t.Fatalf("créer le deuxième établissement de test: %v", err)
	}
	const additionalSchoolCode = "JKLM-2345"
	additionalSchoolCodeHash, err := domaine.HashTeacherCode(additionalSchoolCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO teacher_registration_codes (code_hash, school_id, expires_at)
		VALUES ($1, $2, $3)`, additionalSchoolCodeHash, additionalSchoolID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("créer le code du deuxième établissement: %v", err)
	}
	addedSchool, err := repository.AddTeacherSchool(ctx, teacherID, additionalSchoolCodeHash)
	if err != nil || addedSchool.ID != additionalSchoolID || addedSchool.Name != "Collège test" {
		t.Fatalf("AddTeacherSchool() = %+v, erreur=%v", addedSchool, err)
	}
	teacherSchools, err := repository.ListTeacherSchools(ctx, teacherID)
	if err != nil || len(teacherSchools) != 2 {
		t.Fatalf("établissements du professeur = %+v, erreur=%v", teacherSchools, err)
	}
	if _, err := repository.AddTeacherSchool(ctx, teacherID, additionalSchoolCodeHash); !errors.Is(err, application.ErrInvalidTeacherCode) {
		t.Fatalf("code d'ajout déjà consommé: erreur=%v, attendu ErrInvalidTeacherCode", err)
	}
	const duplicateSchoolCode = "NPQR-6789"
	duplicateSchoolCodeHash, err := domaine.HashTeacherCode(duplicateSchoolCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO teacher_registration_codes (code_hash, school_id, expires_at)
		VALUES ($1, $2, $3)`, duplicateSchoolCodeHash, additionalSchoolID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("créer le code de rattachement dupliqué: %v", err)
	}
	if _, err := repository.AddTeacherSchool(ctx, teacherID, duplicateSchoolCodeHash); !errors.Is(err, application.ErrTeacherSchoolAlreadyAssigned) {
		t.Fatalf("rattachement dupliqué: erreur=%v, attendu ErrTeacherSchoolAlreadyAssigned", err)
	}
	var duplicateCodeUnused bool
	if err := testPool.QueryRow(ctx, `
		SELECT redeemed_at IS NULL
		FROM teacher_registration_codes WHERE code_hash = $1`, duplicateSchoolCodeHash).Scan(&duplicateCodeUnused); err != nil || !duplicateCodeUnused {
		t.Fatalf("un code refusé doit rester utilisable: unused=%t erreur=%v", duplicateCodeUnused, err)
	}
	if _, err := repository.FindSessionByTokenHash(ctx, teacherTokenHash); err != nil {
		t.Fatalf("session professeur absente: %v", err)
	}
	teacher.Phone = stringPointer("+242060000009")
	if _, _, _, _, err := repository.CreateTeacherAccount(ctx, teacher, teacherCodeHash, teacherTokenHash+"2", teacherExpiresAt); !errors.Is(err, application.ErrInvalidTeacherCode) {
		t.Fatalf("code professeur réutilisé: erreur=%v, attendu ErrInvalidTeacherCode", err)
	}
	var teacherCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM users WHERE phone IN ($1, $2)`,
		"+242060000008", "+242060000009").Scan(&teacherCount); err != nil || teacherCount != 1 {
		t.Fatalf("un code déjà utilisé ne doit pas créer un second compte: count=%d erreur=%v", teacherCount, err)
	}

	const userID = "a1b2c3d4-e5f6-4711-8910-111213141516"
	const otherUserID = "b1b2c3d4-e5f6-4711-8910-111213141516"
	const fileID = "c1b2c3d4-e5f6-4711-8910-111213141516"
	const activeSessionID = "d1b2c3d4-e5f6-4711-8910-111213141516"
	const revokedSessionID = "e1b2c3d4-e5f6-4711-8910-111213141516"
	const subjectID = "f1b2c3d4-e5f6-4711-8910-111213141516"

	if _, err := testPool.Exec(ctx, `
		INSERT INTO users (id, first_name, last_name, phone, email, birth_date)
		VALUES ($1, 'Ada', 'Lovelace', '+33123456789', 'ada@example.test', DATE '1815-12-10'),
		       ($2, 'Grace', 'Hopper', NULL, 'grace@example.test', NULL)`,
		userID, otherUserID); err != nil {
		t.Fatalf("créer les utilisateurs de test: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO files (id, owner_user_id, storage_key, original_name, mime_type, size_bytes)
		VALUES ($1, $2, 'profile/test', 'profile.png', 'image/png', 12)`,
		fileID, userID); err != nil {
		t.Fatalf("créer le fichier de profil de test: %v", err)
	}
	if _, err := testPool.Exec(ctx, `INSERT INTO class_subjects (id) VALUES ($1)`, subjectID); err != nil {
		t.Fatalf("créer la matière de test référencée par les préférences: %v", err)
	}
	if _, err := testPool.Exec(ctx, `UPDATE users SET profile_file_id = $1 WHERE id = $2`, fileID, userID); err != nil {
		t.Fatalf("lier le fichier de profil de test: %v", err)
	}

	id, err := domaine.ParseUserID(userID)
	if err != nil {
		t.Fatal(err)
	}
	user, err := repository.ReadUser(ctx, id)
	if err != nil {
		t.Fatalf("ReadUser() erreur inattendue: %v", err)
	}
	if user.FirstName != "Ada" || user.Email == nil || *user.Email != "ada@example.test" || user.ProfileFileID == nil || *user.ProfileFileID != fileID {
		t.Fatalf("profil utilisateur inattendu: %+v", user)
	}
	if _, err := repository.ReadUser(ctx, domaine.UserID(otherUserID+"invalid")); !errors.Is(err, domaine.ErrInvalidUserID) {
		t.Fatalf("identifiant invalide: erreur=%v", err)
	}
	if _, err := repository.ReadUser(ctx, mustUserID(t, "01111111-1111-4111-8111-111111111111")); !errors.Is(err, domaine.ErrUserNotFound) {
		t.Fatalf("utilisateur absent: erreur=%v", err)
	}

	roles, err := repository.ListRoles(ctx, id)
	if err != nil || len(roles) != 0 {
		t.Fatalf("rôles initiaux = %v, erreur = %v", roles, err)
	}
	if err := repository.AssignRole(ctx, id, domaine.RoleStudent); err != nil {
		t.Fatalf("AssignRole() erreur inattendue: %v", err)
	}
	if err := repository.AssignRole(ctx, id, domaine.RoleTeacher); err != nil {
		t.Fatalf("AssignRole() second rôle erreur inattendue: %v", err)
	}
	roles, err = repository.ListRoles(ctx, id)
	if err != nil || len(roles) != 2 || roles[0] != domaine.RoleStudent || roles[1] != domaine.RoleTeacher {
		t.Fatalf("rôles persistés = %v, erreur = %v", roles, err)
	}
	if err := repository.AssignRole(ctx, id, domaine.RoleStudent); !errors.Is(err, domaine.ErrRoleAlreadyAssigned) {
		t.Fatalf("rôle en double: erreur=%v", err)
	}

	if _, err := repository.ReadPreferences(ctx, id); !errors.Is(err, domaine.ErrPreferencesNotFound) {
		t.Fatalf("préférences absentes: erreur=%v", err)
	}
	learningStyle, err := json.Marshal(map[string]string{"mode": "focus"})
	if err != nil {
		t.Fatal(err)
	}
	preferences := domaine.Preferences{
		UserID:        id,
		LastSubjectID: stringPointer(subjectID),
		LearningStyle: learningStyle,
	}
	if err := repository.SavePreferences(ctx, preferences); err != nil {
		t.Fatalf("SavePreferences() erreur inattendue: %v", err)
	}
	storedPreferences, err := repository.ReadPreferences(ctx, id)
	if err != nil {
		t.Fatalf("ReadPreferences() erreur inattendue: %v", err)
	}
	if storedPreferences.LastSubjectID == nil || *storedPreferences.LastSubjectID != subjectID || string(storedPreferences.LearningStyle) != string(learningStyle) {
		t.Fatalf("préférences persistées inattendues: %+v", storedPreferences)
	}

	now := time.Now().UTC()
	if _, err := testPool.Exec(ctx, `
		INSERT INTO auth_sessions (id, user_id, token_hash, expires_at)
		VALUES ($1, $2, 'active-hash', $3)`,
		activeSessionID, userID, now.Add(time.Hour)); err != nil {
		t.Fatalf("créer la session active: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO auth_sessions (id, user_id, token_hash, expires_at, revoked_at)
		VALUES ($1, $2, 'revoked-hash', $3, $4)`,
		revokedSessionID, userID, now.Add(time.Hour), now); err != nil {
		t.Fatalf("créer la session révoquée: %v", err)
	}

	session, err := repository.FindSessionByTokenHash(ctx, "active-hash")
	if err != nil {
		t.Fatalf("FindSessionByTokenHash() erreur inattendue: %v", err)
	}
	if !session.IsActiveAt(now) {
		t.Fatal("la session future non révoquée devrait être active")
	}
	revoked, err := repository.FindSessionByTokenHash(ctx, "revoked-hash")
	if err != nil {
		t.Fatalf("lire la session révoquée: %v", err)
	}
	if revoked.IsActiveAt(now) {
		t.Fatal("une session révoquée ne doit pas être active")
	}
	if _, err := repository.FindSessionByTokenHash(ctx, "missing-hash"); !errors.Is(err, domaine.ErrSessionNotFound) {
		t.Fatalf("session absente: erreur=%v", err)
	}

	sessions, err := repository.ListSessions(ctx, id)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("sessions persistées = %d, erreur = %v", len(sessions), err)
	}
	sessionID, err := domaine.ParseSessionID(activeSessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.RevokeSession(ctx, sessionID, id); err != nil {
		t.Fatalf("RevokeSession() erreur inattendue: %v", err)
	}
	revoked, err = repository.FindSessionByTokenHash(ctx, "active-hash")
	if err != nil || revoked.IsActiveAt(time.Now().UTC()) {
		t.Fatalf("session après révocation: %+v, erreur=%v", revoked, err)
	}
	if err := repository.RevokeSession(ctx, sessionID, mustUserID(t, otherUserID)); !errors.Is(err, domaine.ErrSessionNotFound) {
		t.Fatalf("révocation par un autre utilisateur: erreur=%v", err)
	}

	testSessionAuthenticationAndHTTP(ctx, t, testPool, testConfig, repository, userID, otherUserID)
}

func testSessionAuthenticationAndHTTP(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	poolConfig *pgxpool.Config,
	repository *Repository,
	userID, deletedUserID string,
) {
	t.Helper()
	const token = "integration-only-session-token-4c1df0b52a7a"
	const tokenSessionID = "61111111-1111-4111-8111-111111111111"
	const deletedToken = "integration-only-deleted-user-token-c8d92f15"
	const deletedSessionID = "62222222-2222-4222-8222-222222222222"
	const persistentToken = "integration-only-reconnect-session-6ba714e9"
	const persistentSessionID = "63333333-3333-4333-8333-333333333333"
	now := time.Now().UTC()
	tokenHash := sha256.Sum256([]byte(token))
	deletedTokenHash := sha256.Sum256([]byte(deletedToken))
	persistentTokenHash := sha256.Sum256([]byte(persistentToken))

	if _, err := pool.Exec(ctx, `UPDATE users SET deleted_at = $1 WHERE id = $2`, now, deletedUserID); err != nil {
		t.Fatalf("marquer le compte de test comme supprimé: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO auth_sessions (id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4),
		       ($5, $6, $7, $4),
		       ($8, $2, $9, $4)`,
		tokenSessionID, userID, hex.EncodeToString(tokenHash[:]), now.Add(time.Hour),
		deletedSessionID, deletedUserID, hex.EncodeToString(deletedTokenHash[:]),
		persistentSessionID, hex.EncodeToString(persistentTokenHash[:])); err != nil {
		t.Fatalf("créer les sessions Bearer de test: %v", err)
	}

	authenticator := newIntegrationAuthenticator(t, repository, now)
	principal, err := authenticator.AuthenticateSession(ctx, token)
	if err != nil {
		t.Fatalf("authentifier le Bearer persisté: %v", err)
	}
	if principal.UserID().String() != userID || principal.SessionID().String() != tokenSessionID {
		t.Fatalf("principal issu de PostgreSQL inattendu: user=%s session=%s", principal.UserID(), principal.SessionID())
	}
	if _, err := authenticator.AuthenticateSession(ctx, "unknown-integration-token"); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("jeton inconnu: erreur=%v, attendu ErrUnauthenticated", err)
	}
	if _, err := authenticator.AuthenticateSession(ctx, deletedToken); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("compte supprimé: erreur=%v, attendu ErrUnauthenticated", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	requireSession, err := identitehttp.RequireSession(authenticator, logger)
	if err != nil {
		t.Fatalf("construire le middleware Bearer: %v", err)
	}
	protectedHandler := requireSession(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		authenticated, ok := identitehttp.PrincipalFromContext(r.Context())
		if !ok {
			stdhttp.Error(w, "principal absent", stdhttp.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"user_id": authenticated.UserID().String()})
	}))
	request := httptest.NewRequest(stdhttp.MethodGet, "/integration/protected", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	protectedHandler.ServeHTTP(response, request)
	if response.Code != stdhttp.StatusOK {
		t.Fatalf("middleware avec session valide: statut=%d body=%s", response.Code, response.Body.String())
	}
	var responseBody map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &responseBody); err != nil {
		t.Fatalf("décoder la réponse HTTP de test: %v", err)
	}
	if responseBody["user_id"] != userID || strings.Contains(response.Body.String(), token) {
		t.Fatalf("réponse HTTP incorrecte ou secrète: %s", response.Body.String())
	}
	invalidRequest := httptest.NewRequest(stdhttp.MethodGet, "/integration/protected", nil)
	invalidRequest.Header.Set("Authorization", "Bearer unknown-integration-token")
	invalidResponse := httptest.NewRecorder()
	protectedHandler.ServeHTTP(invalidResponse, invalidRequest)
	if invalidResponse.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("middleware avec jeton inconnu: statut=%d body=%s", invalidResponse.Code, invalidResponse.Body.String())
	}
	if strings.Contains(invalidResponse.Body.String(), token) {
		t.Fatal("la réponse HTTP de refus ne doit pas exposer le secret")
	}

	sessionID, err := domaine.ParseSessionID(tokenSessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.RevokeSession(ctx, sessionID, mustUserID(t, userID)); err != nil {
		t.Fatalf("révoquer la session Bearer de test: %v", err)
	}
	if _, err := authenticator.AuthenticateSession(ctx, token); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("Bearer après révocation: erreur=%v, attendu ErrUnauthenticated", err)
	}

	if _, err := authenticator.AuthenticateSession(ctx, persistentToken); err != nil {
		t.Fatalf("session persistante avant reconnexion: %v", err)
	}
	pool.Close()
	reconnectedPool, err := pgxpool.NewWithConfig(ctx, poolConfig.Copy())
	if err != nil {
		t.Fatalf("reconnecter le pool PostgreSQL de test: %v", err)
	}
	defer reconnectedPool.Close()
	if err := reconnectedPool.Ping(ctx); err != nil {
		t.Fatalf("vérifier le pool PostgreSQL reconnecté: %v", err)
	}
	reconnectedRepository, err := NewRepository(reconnectedPool)
	if err != nil {
		t.Fatalf("reconstruire le repository après reconnexion: %v", err)
	}
	reconnectedAuthenticator := newIntegrationAuthenticator(t, reconnectedRepository, now)
	if _, err := reconnectedAuthenticator.AuthenticateSession(ctx, persistentToken); err != nil {
		t.Fatalf("session active après reconnexion PostgreSQL: %v", err)
	}
	if _, err := reconnectedAuthenticator.AuthenticateSession(ctx, token); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("révocation conservée après reconnexion PostgreSQL: erreur=%v", err)
	}

	persistentID, err := domaine.ParseSessionID(persistentSessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := reconnectedRepository.RevokeSession(ctx, persistentID, mustUserID(t, userID)); err != nil {
		t.Fatalf("révoquer la session après reconnexion: %v", err)
	}
	reconnectedPool.Close()

	finalPool, err := pgxpool.NewWithConfig(ctx, poolConfig.Copy())
	if err != nil {
		t.Fatalf("reconnecter après révocation persistante: %v", err)
	}
	defer finalPool.Close()
	finalRepository, err := NewRepository(finalPool)
	if err != nil {
		t.Fatalf("reconstruire le repository après révocation: %v", err)
	}
	finalAuthenticator := newIntegrationAuthenticator(t, finalRepository, now)
	if _, err := finalAuthenticator.AuthenticateSession(ctx, persistentToken); !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("session révoquée après une nouvelle reconnexion: erreur=%v", err)
	}
}

func verifyReminderSyncFoundation(
	t *testing.T,
	ctx context.Context,
	repository *Repository,
	userID domaine.UserID,
) {
	t.Helper()

	remindAt := time.Date(2026, 11, 26, 9, 30, 0, 0, time.UTC)
	create := application.ReminderSyncOperation{
		OperationID: "41111111-1111-4111-8111-111111111111",
		ClientID:    "offline-sync-test-reminder",
		Kind:        "upsert",
		BaseVersion: 0,
		Title:       "Test de synchronisation",
		RemindAt:    remindAt,
	}
	results, cursor, err := repository.PushReminderOperations(ctx, userID.String(), []application.ReminderSyncOperation{create})
	if err != nil || cursor != 1 || len(results) != 1 || results[0].Status != "applied" || results[0].Reminder == nil || results[0].Reminder.Version != 1 {
		t.Fatalf("création synchronisée inattendue: résultats=%+v curseur=%d erreur=%v", results, cursor, err)
	}

	replayed, replayCursor, err := repository.PushReminderOperations(ctx, userID.String(), []application.ReminderSyncOperation{create})
	if err != nil || replayCursor != cursor || len(replayed) != 1 || replayed[0].Reminder == nil || replayed[0].Reminder.ID != results[0].Reminder.ID {
		t.Fatalf("rejeu idempotent inattendu: résultats=%+v curseur=%d erreur=%v", replayed, replayCursor, err)
	}
	var reminderCount int
	userUUID, err := uuidValue(userID.String())
	if err != nil {
		t.Fatalf("convertir l'identifiant du compte de test: %v", err)
	}
	if err := repository.pool.QueryRow(ctx, `
		SELECT count(*) FROM reminders WHERE user_id = $1 AND client_id = $2
	`, userUUID, create.ClientID).Scan(&reminderCount); err != nil || reminderCount != 1 {
		t.Fatalf("le rejeu ne doit pas dupliquer le rappel: nombre=%d erreur=%v", reminderCount, err)
	}

	reusedID := create
	reusedID.Title = "Contenu différent avec le même identifiant"
	if _, _, err := repository.PushReminderOperations(ctx, userID.String(), []application.ReminderSyncOperation{reusedID}); !errors.Is(err, application.ErrReminderSyncOperationIDReused) {
		t.Fatalf("un identifiant réutilisé avec un autre contenu doit être refusé: %v", err)
	}

	stale := create
	stale.OperationID = "42222222-2222-4222-8222-222222222222"
	stale.BaseVersion = 0
	stale.Title = "Modification locale en conflit"
	conflicts, conflictCursor, err := repository.PushReminderOperations(ctx, userID.String(), []application.ReminderSyncOperation{stale})
	if err != nil || conflictCursor != cursor || len(conflicts) != 1 || conflicts[0].Status != "conflict" || conflicts[0].Reminder == nil || conflicts[0].Reminder.Title != create.Title {
		t.Fatalf("le conflit doit conserver la version serveur: résultats=%+v curseur=%d erreur=%v", conflicts, conflictCursor, err)
	}

	deletion := application.ReminderSyncOperation{
		OperationID: "43333333-3333-4333-8333-333333333333",
		ClientID:    create.ClientID,
		Kind:        "delete",
		BaseVersion: 1,
	}
	deleted, deleteCursor, err := repository.PushReminderOperations(ctx, userID.String(), []application.ReminderSyncOperation{deletion})
	if err != nil || deleteCursor != 2 || len(deleted) != 1 || deleted[0].Status != "applied" || deleted[0].Reminder == nil || deleted[0].Reminder.DeletedAt == nil {
		t.Fatalf("tombstone de suppression inattendu: résultats=%+v curseur=%d erreur=%v", deleted, deleteCursor, err)
	}

	firstPage, nextCursor, err := repository.PullReminderChanges(ctx, userID.String(), 0, 1)
	if err != nil || len(firstPage) != 1 || firstPage[0].Cursor != 1 || nextCursor != 1 || firstPage[0].Operation != "upsert" {
		t.Fatalf("première page du curseur incorrecte: changements=%+v curseur=%d erreur=%v", firstPage, nextCursor, err)
	}
	secondPage, nextCursor, err := repository.PullReminderChanges(ctx, userID.String(), nextCursor, 1)
	if err != nil || len(secondPage) != 1 || secondPage[0].Cursor != 2 || nextCursor != 2 || secondPage[0].Operation != "delete" || secondPage[0].Reminder.DeletedAt == nil {
		t.Fatalf("page contenant le tombstone incorrecte: changements=%+v curseur=%d erreur=%v", secondPage, nextCursor, err)
	}

	otherBirthDate := time.Date(2010, 6, 7, 0, 0, 0, 0, time.UTC)
	otherTermsAcceptedAt := time.Now().UTC()
	otherUserID, _, _, err := repository.CreateStudentAccount(
		ctx,
		domaine.User{
			FirstName:       "Autre",
			LastName:        "Compte",
			Phone:           stringPointer("+242060000008"),
			Gender:          stringPointer("female"),
			BirthDate:       &otherBirthDate,
			TermsAcceptedAt: &otherTermsAcceptedAt,
		},
		strings.Repeat("d", 64),
		time.Now().UTC().Add(15*time.Minute),
		strings.Repeat("e", 64),
		time.Now().UTC().Add(7*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("créer le second compte de test: %v", err)
	}
	otherChanges, otherCursor, err := repository.PullReminderChanges(ctx, otherUserID.String(), 0, 100)
	if err != nil || len(otherChanges) != 0 || otherCursor != 0 {
		t.Fatalf("le second compte ne doit voir aucun changement du premier: changements=%+v curseur=%d erreur=%v", otherChanges, otherCursor, err)
	}
}

func newIntegrationAuthenticator(t *testing.T, repository *Repository, now time.Time) *application.AuthenticateSession {
	t.Helper()
	authenticator, err := application.NewAuthenticateSession(repository, repository, repository, fixedIntegrationClock{now})
	if err != nil {
		t.Fatalf("construire l'authentificateur PostgreSQL: %v", err)
	}
	return authenticator
}

type fixedIntegrationClock struct{ now time.Time }

func (c fixedIntegrationClock) Maintenant() time.Time { return c.now }

func databaseURLForSchema(databaseURL, schema string) (string, error) {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return "", fmt.Errorf("analyser l'URL de test: %w", err)
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return "", errors.New("IDENTITE_TEST_DATABASE_URL doit être une URL postgres:// ou postgresql://")
	}
	query := parsed.Query()
	query.Set("search_path", pgx.Identifier{schema}.Sanitize())
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func applyIdentityMigrations(ctx context.Context, databaseURL string) error {
	goose, err := exec.LookPath("goose")
	if err != nil {
		return errors.New("CLI Goose introuvable dans PATH")
	}
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("localiser le fichier de test pour résoudre bd/migrations")
	}
	repositoryRoot := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", "..", "..", ".."))
	migrationsPath := filepath.Join(repositoryRoot, "bd", "migrations")
	command := exec.CommandContext(ctx, goose, "-dir", migrationsPath, "postgres", databaseURL, "up")
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		return fmt.Errorf("goose up a échoué: %w", err)
	}
	return nil
}

func testSchemaName(t *testing.T) string {
	t.Helper()
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		t.Fatalf("générer le suffixe du schéma de test: %v", err)
	}
	return "identite_test_" + hex.EncodeToString(bytes[:])
}

func mustUserID(t *testing.T, value string) domaine.UserID {
	t.Helper()
	id, err := domaine.ParseUserID(value)
	if err != nil {
		t.Fatalf("UUID de test invalide: %v", err)
	}
	return id
}

func stringPointer(value string) *string {
	return &value
}

func intPointer(value int) *int {
	return &value
}
