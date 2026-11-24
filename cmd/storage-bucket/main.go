package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/plateforme/configuration"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

// nil désactive le filtre MIME Supabase; la limite de taille reste appliquée.
var typesMIME []string

func run() error {
	urlFlag := flag.String("url", "", "URL du projet Supabase (ou SUPABASE_URL)")
	keyFlag := flag.String("key", "", "clé service_role (ou SUPABASE_SERVICE_ROLE_KEY)")
	bucketFlag := flag.String("bucket", "", "nom du bucket (ou SUPABASE_STORAGE_BUCKET, sinon sac)")
	envFile := flag.String("env-file", ".env", "fichier .env lu pour les variables absentes")
	tailleMax := flag.Int64("max-upload", 20<<20, "taille maximale d'un fichier, en octets")
	flag.Parse()

	baseURL := premierNonVide(*urlFlag, configuration.ValeurEnv(*envFile, "SUPABASE_URL"))
	cle := premierNonVide(*keyFlag, configuration.ValeurEnv(*envFile, "SUPABASE_SERVICE_ROLE_KEY"))
	bucket := premierNonVide(
		*bucketFlag,
		configuration.ValeurEnv(*envFile, "SUPABASE_STORAGE_BUCKET"),
		"sac",
	)
	if baseURL == "" || cle == "" {
		return fmt.Errorf(
			"SUPABASE_URL et SUPABASE_SERVICE_ROLE_KEY sont requis (environnement ou %s)",
			*envFile,
		)
	}
	if *tailleMax < 1 {
		return errors.New("-max-upload doit être positif")
	}

	adaptateur, err := stockage.NewSupabase(baseURL, bucket, cle)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := adaptateur.AssurerBucket(ctx, *tailleMax, typesMIME); err != nil {
		return err
	}
	fmt.Printf("Bucket privé prêt : %s (limite %d octets)\n", bucket, *tailleMax)
	return nil
}

func premierNonVide(valeurs ...string) string {
	for _, valeur := range valeurs {
		if strings.TrimSpace(valeur) != "" {
			return strings.TrimSpace(valeur)
		}
	}
	return ""
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
