package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestTableAbsenteReconnaitLaTableNonMigree(t *testing.T) {
	erreur := fmt.Errorf("lister les sources: %w", &pgconn.PgError{
		Code:           "42P01",
		Message:        `relation "course_sources" does not exist`,
		ConstraintName: "course_sources",
	})

	if !tableAbsente(erreur) {
		t.Fatal("une erreur 42P01 doit être reconnue comme table absente")
	}
}

func TestTableAbsenteIgnoreLesAutresErreurs(t *testing.T) {
	cas := map[string]error{
		"erreur métier":  errors.New("relation course_sources does not exist"),
		"autre code SQL": &pgconn.PgError{Code: "42703", Message: "column does not exist"},
		"nil":            nil,
	}

	for nom, err := range cas {
		if tableAbsente(err) {
			t.Fatalf("%s: l'erreur ne doit pas être prise pour une table absente", nom)
		}
	}
}
