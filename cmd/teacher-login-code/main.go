package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/modules/identite/infrastructure/postgres"
	"github.com/amarie/likomi-one-backend/internal/plateforme/configuration"
	"github.com/jackc/pgx/v5/pgxpool"
)

// commande d'administration : remet à un professeur déjà inscrit un code de
// reconnexion. Le code clair n'est affiché qu'une fois, dans la console.
func run() error {
	contact := flag.String("contact", "", "numéro (+242… ou 9 chiffres) ou mail du professeur")
	userID := flag.String("user-id", "", "identifiant UUID du professeur (au lieu de -contact)")
	validFor := flag.Duration("valid-for", 30*24*time.Hour, "durée de validité du code")
	envFile := flag.String("env-file", ".env", "fichier .env lu pour DATABASE_URL s'il n'est pas défini")
	flag.Parse()

	if *validFor <= 0 {
		return errors.New("la durée -valid-for doit être positive")
	}
	recherche := strings.TrimSpace(*userID)
	if recherche == "" {
		normalise, err := normaliserRecherche(*contact)
		if err != nil {
			return err
		}
		recherche = normalise
	}
	databaseURL := configuration.ValeurEnv(*envFile, "DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf(
			"DATABASE_URL doit être défini dans l'environnement ou dans %s",
			*envFile,
		)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("créer la connexion PostgreSQL: %w", err)
	}
	defer pool.Close()

	repository, err := postgres.NewRepository(pool)
	if err != nil {
		return err
	}
	professeur, err := repository.FindLoginUser(ctx, recherche)
	if errors.Is(err, domaine.ErrUserNotFound) {
		return fmt.Errorf("aucun professeur avec « %s »", recherche)
	}
	if err != nil {
		return err
	}
	if !estProfesseur(professeur.Roles) {
		return errors.New("ce compte n'est pas un professeur")
	}

	code, codeHash, err := domaine.GenerateTeacherCode()
	if err != nil {
		return fmt.Errorf("générer le code: %w", err)
	}
	expires := time.Now().UTC().Add(*validFor)
	if err := repository.CreateTeacherLoginCode(
		ctx,
		professeur.ID,
		codeHash,
		expires,
	); err != nil {
		return err
	}

	fmt.Printf("Professeur : %s %s (%s)\n", professeur.FirstName, professeur.LastName, recherche)
	fmt.Printf("Code de reconnexion (à communiquer une seule fois) : %s\n", code)
	fmt.Printf("Valable jusqu'au %s\n", expires.Local().Format("02/01/2006 15:04"))
	return nil
}

func estProfesseur(roles []string) bool {
	for _, role := range roles {
		if role == domaine.RoleTeacher.String() {
			return true
		}
	}
	return false
}

// normaliserRecherche accepte un mail ou un numéro à 9 chiffres, et le ramène
// au format stocké en base.
func normaliserRecherche(contact string) (string, error) {
	contact = strings.TrimSpace(contact)
	if contact == "" {
		return "", errors.New("indique -contact ou -user-id")
	}
	if strings.Contains(contact, "@") {
		return strings.ToLower(contact), nil
	}
	digits := strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "").Replace(contact)
	switch {
	case strings.HasPrefix(digits, "+242"):
	case strings.HasPrefix(digits, "242"):
		digits = "+" + digits
	case len(digits) == 9:
		digits = "+242" + digits
	}
	if len(digits) != 13 {
		return "", errors.New("-contact doit être un mail ou un numéro à 9 chiffres")
	}
	return digits, nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
