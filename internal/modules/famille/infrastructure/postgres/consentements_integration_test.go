package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amarie/likomi-one-backend/internal/modules/famille/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/famille/domain"
)

func TestConsentRepositoryPostgreSQL(t *testing.T) {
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

	schema := consentTestSchemaName(t)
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
	migrationURL, err := consentDatabaseURLForSchema(databaseURL, schema)
	if err != nil {
		t.Fatalf("préparer l'URL Goose du schéma isolé: %v", err)
	}
	if err := applyConsentMigrations(ctx, migrationURL); err != nil {
		t.Fatalf("appliquer les migrations Goose dans le schéma isolé: %v", err)
	}

	var studentID, parentID, otherParentID, expiredStudentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO users (first_name, last_name, phone)
		VALUES ('Élève', 'Consentement', '+242060000901')
		RETURNING id
	`).Scan(&studentID); err != nil {
		t.Fatalf("créer l'élève de test: %v", err)
	}
	if err := testPool.QueryRow(ctx, `
		INSERT INTO users (first_name, last_name, phone)
		VALUES ('Parent', 'Vérifié', '+242060000902')
		RETURNING id
	`).Scan(&parentID); err != nil {
		t.Fatalf("créer le parent de test: %v", err)
	}
	if err := testPool.QueryRow(ctx, `
		INSERT INTO users (first_name, last_name, phone)
		VALUES ('Autre', 'Parent', '+242060000903')
		RETURNING id
	`).Scan(&otherParentID); err != nil {
		t.Fatalf("créer le second parent de test: %v", err)
	}
	if err := testPool.QueryRow(ctx, `
		INSERT INTO users (first_name, last_name, phone)
		VALUES ('Élève', 'Expiré', '+242060000904')
		RETURNING id
	`).Scan(&expiredStudentID); err != nil {
		t.Fatalf("créer le second élève de test: %v", err)
	}
	repository, err := NewRepository(testPool)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	expiresAt := now.Add(24 * time.Hour)
	const firstHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const secondHash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	firstID, err := repository.CreateOrRotateConsent(ctx, studentID, firstHash, now, expiresAt)
	if err != nil {
		t.Fatalf("créer la demande: %v", err)
	}
	secondID, err := repository.CreateOrRotateConsent(ctx, studentID, secondHash, now.Add(time.Minute), expiresAt)
	if err != nil || secondID != firstID {
		t.Fatalf("renouveler la demande: id=%q err=%v, attendu le même identifiant", secondID, err)
	}
	if _, err := repository.ReadInvitation(ctx, firstHash); !errors.Is(err, application.ErrConsentNotFound) {
		t.Fatalf("l'ancienne référence doit être invalidée: %v", err)
	}
	invitation, err := repository.ReadInvitation(ctx, secondHash)
	if err != nil || invitation.FirstName != "Élève" || invitation.Status != domaine.ConsentPending {
		t.Fatalf("l'invitation renouvelée est incorrecte: %+v err=%v", invitation, err)
	}

	if _, err := repository.DecideConsent(ctx, secondHash, parentID, domaine.DecisionAccepted, now); !errors.Is(err, application.ErrGuardianNotVerified) {
		t.Fatalf("la possession du QR doit échouer sans lien vérifié: %v", err)
	}
	if _, err := repository.DecideConsent(ctx, secondHash, otherParentID, domaine.DecisionAccepted, now); !errors.Is(err, application.ErrGuardianNotVerified) {
		t.Fatalf("un parent non relié ne doit pas décider: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO parent_child_links (
			parent_user_id, child_user_id, relation, verified_at, verification_method
		)
		VALUES ($1, $2, 'tuteur', $3, 'school_review')
	`, parentID, studentID, now); err != nil {
		t.Fatalf("créer le lien parent vérifié de test: %v", err)
	}
	decision, err := repository.DecideConsent(ctx, secondHash, parentID, domaine.DecisionAccepted, now)
	if err != nil || decision.Status != domaine.ConsentApproved {
		t.Fatalf("enregistrer l'acceptation: %+v err=%v", decision, err)
	}
	if _, err := repository.DecideConsent(ctx, secondHash, parentID, domaine.DecisionAccepted, now.Add(time.Minute)); err != nil {
		t.Fatalf("répéter la même décision doit être idempotent: %v", err)
	}
	if _, err := repository.DecideConsent(ctx, secondHash, parentID, domaine.DecisionRefused, now.Add(time.Minute)); !errors.Is(err, application.ErrConsentConflict) {
		t.Fatalf("une décision contradictoire doit être refusée: %v", err)
	}
	var decisionCount int
	if err := testPool.QueryRow(ctx, `
		SELECT count(*)
		FROM parental_consent_decisions
		WHERE consent_id = $1
	`, firstID).Scan(&decisionCount); err != nil || decisionCount != 1 {
		t.Fatalf("historique non idempotent: count=%d err=%v", decisionCount, err)
	}

	_, err = repository.CreateOrRotateConsent(
		ctx,
		expiredStudentID,
		"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		now.Add(2*time.Minute),
		now.Add(time.Minute),
	)
	if err != nil {
		t.Fatalf("créer la demande expirée: %v", err)
	}
	if _, err := repository.DecideConsent(
		ctx,
		"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		parentID,
		domaine.DecisionAccepted,
		now.Add(2*time.Minute),
	); !errors.Is(err, application.ErrConsentExpired) {
		t.Fatalf("une demande expirée ne doit pas être acceptée: %v", err)
	}
	if _, err := repository.CreateOrRotateConsent(
		ctx,
		studentID,
		"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		now.Add(3*time.Minute),
		now.Add(27*time.Hour),
	); !errors.Is(err, application.ErrConsentAlreadyGranted) {
		t.Fatalf("une autorisation déjà accordée ne doit pas être dupliquée: %v", err)
	}
}

func consentDatabaseURLForSchema(databaseURL, schema string) (string, error) {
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

func applyConsentMigrations(ctx context.Context, databaseURL string) error {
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

func consentTestSchemaName(t *testing.T) string {
	t.Helper()
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		t.Fatalf("générer le suffixe du schéma de test: %v", err)
	}
	return "famille_test_" + hex.EncodeToString(bytes[:])
}
