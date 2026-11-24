package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
	"github.com/amarie/likomi-one-backend/internal/plateforme/configuration"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func run() error {
	schoolIDArg := flag.String("school-id", "", "identifiant UUID de l'établissement")
	validFor := flag.Duration("valid-for", 90*24*time.Hour, "durée de validité du code")
	envFile := flag.String("env-file", ".env", "fichier .env lu pour DATABASE_URL s'il n'est pas défini")
	flag.Parse()
	if *schoolIDArg == "" {
		return errors.New("le paramètre -school-id est requis")
	}
	if *validFor <= 0 {
		return errors.New("la durée -valid-for doit être positive")
	}

	var schoolID pgtype.UUID
	if err := schoolID.Scan(*schoolIDArg); err != nil || !schoolID.Valid {
		return errors.New("-school-id doit être un UUID valide")
	}
	databaseURL := configuration.ValeurEnv(*envFile, "DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf(
			"DATABASE_URL doit être défini dans l'environnement ou dans %s",
			*envFile,
		)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("créer la connexion PostgreSQL: %w", err)
	}
	defer pool.Close()

	code, codeHash, err := domaine.GenerateTeacherCode()
	if err != nil {
		return fmt.Errorf("générer le code professeur: %w", err)
	}
	if err := genere.New(pool).CreateTeacherRegistrationCode(ctx, genere.CreateTeacherRegistrationCodeParams{
		CodeHash:  codeHash,
		SchoolID:  schoolID,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(*validFor).UTC(), Valid: true},
	}); err != nil {
		return fmt.Errorf("enregistrer le code professeur: %w", err)
	}

	fmt.Printf("Code professeur (à communiquer une seule fois) : %s\n", code)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
