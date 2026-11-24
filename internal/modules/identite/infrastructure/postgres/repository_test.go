package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

func TestUserFromRowMapsNullableFieldsAndOmitsPublicLinkCodes(t *testing.T) {
	var id pgtype.UUID
	if err := id.Scan("a1b2c3d4-e5f6-4711-8910-111213141516"); err != nil {
		t.Fatal(err)
	}
	row := genere.GetUserRow{
		ID:        id,
		FirstName: "Ada",
		LastName:  "Lovelace",
		CreatedAt: pgtype.Timestamptz{Valid: true},
		UpdatedAt: pgtype.Timestamptz{Valid: true},
	}

	user, err := userFromRow(row)
	if err != nil {
		t.Fatalf("userFromRow() erreur inattendue: %v", err)
	}
	if user.ID.String() != id.String() || user.FirstName != "Ada" {
		t.Fatalf("utilisateur inattendu: %+v", user)
	}
	if user.Phone != nil || user.Email != nil || user.ProfileFileID != nil || user.DeletedAt != nil {
		t.Fatal("les colonnes SQL NULL doivent rester nulles dans le modèle")
	}
}

func TestUUIDValueRejectsMalformedIdentifier(t *testing.T) {
	if _, err := uuidValue("not-a-uuid"); !errors.Is(err, domaine.ErrInvalidUserID) {
		t.Fatalf("erreur = %v, attendu ErrInvalidUserID", err)
	}
}

func TestRolesFromValuesConvertsOnlySchemaRoles(t *testing.T) {
	roles, err := rolesFromValues([]string{"student", "parent"})
	if err != nil {
		t.Fatalf("rolesFromValues() erreur inattendue: %v", err)
	}
	if len(roles) != 2 || roles[0] != domaine.RoleStudent || roles[1] != domaine.RoleParent {
		t.Fatalf("rôles inattendus: %v", roles)
	}
	if _, err := rolesFromValues([]string{"admin"}); err == nil {
		t.Fatal("un rôle absent de l'ENUM doit être rejeté")
	}
}

func TestPreferencesFromRowPreservesNullAndJSON(t *testing.T) {
	var userID pgtype.UUID
	if err := userID.Scan("a1b2c3d4-e5f6-4711-8910-111213141516"); err != nil {
		t.Fatal(err)
	}
	row := genere.StudentPreference{
		UserID:        userID,
		LearningStyle: []byte(`{"mode":"focus"}`),
		UpdatedAt:     pgtype.Timestamptz{Valid: true},
	}

	preferences, err := preferencesFromRow(row)
	if err != nil {
		t.Fatalf("preferencesFromRow() erreur inattendue: %v", err)
	}
	if preferences.UserID.String() != userID.String() || string(preferences.LearningStyle) != `{"mode":"focus"}` {
		t.Fatalf("préférences inattendues: %+v", preferences)
	}
	if preferences.LastSubjectID != nil {
		t.Fatal("last_subject_id NULL doit rester nil")
	}
}

func TestSessionFromFieldsKeepsRevocationStateWithoutTokenHash(t *testing.T) {
	var sessionID, userID pgtype.UUID
	if err := sessionID.Scan("b1b2c3d4-e5f6-4711-8910-111213141516"); err != nil {
		t.Fatal(err)
	}
	if err := userID.Scan("a1b2c3d4-e5f6-4711-8910-111213141516"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	session, err := sessionFromFields(
		sessionID,
		userID,
		pgtype.Timestamptz{Time: now.Add(time.Hour), Valid: true},
		pgtype.Timestamptz{Time: now, Valid: true},
		pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true},
	)
	if err != nil {
		t.Fatalf("sessionFromFields() erreur inattendue: %v", err)
	}
	if session.RevokedAt == nil || session.IsActiveAt(now) {
		t.Fatalf("état de révocation perdu: %+v", session)
	}
}

func TestRepositoryPropagatesDatabaseErrors(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatalf("créer le pool sans connexion: %v", err)
	}
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("NewRepository() erreur inattendue: %v", err)
	}
	pool.Close()

	id, err := domaine.ParseUserID("a1b2c3d4-e5f6-4711-8910-111213141516")
	if err != nil {
		t.Fatal(err)
	}
	_, err = repository.ReadUser(context.Background(), id)
	if err == nil {
		t.Fatal("une erreur de pool fermé doit être propagée")
	}
	if errors.Is(err, domaine.ErrUserNotFound) {
		t.Fatal("une erreur technique ne doit pas être convertie en utilisateur absent")
	}
}
