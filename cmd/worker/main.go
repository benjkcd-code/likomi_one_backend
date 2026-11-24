package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/amarie/likomi-one-backend/internal/application"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees"
	"github.com/amarie/likomi-one-backend/internal/plateforme/configuration"
	"github.com/amarie/likomi-one-backend/internal/plateforme/journalisation"
)

func run() error {
	envFile := flag.String("env-file", ".env", "fichier .env chargé au démarrage (vide pour l'ignorer)")
	flag.Parse()
	if *envFile != "" {
		ajoutees, err := configuration.ChargerVariables(*envFile)
		if err != nil {
			return fmt.Errorf("charger %s: %w", *envFile, err)
		}
		if ajoutees > 0 {
			slog.Info("variables chargées depuis le fichier d'environnement",
				"fichier", *envFile, "variables", ajoutees)
		}
	}

	cfg, err := configuration.Charger()
	if err != nil {
		return fmt.Errorf("charger la configuration: %w", err)
	}

	logger := journalisation.Nouveau(cfg.LogLevel, cfg.Environment).With("app", cfg.AppName)
	pool, err := base_de_donnees.NouveauPool(context.Background(), cfg)
	if err != nil {
		return fmt.Errorf("initialiser le pool PostgreSQL: %w", err)
	}
	defer pool.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return application.DemarrerWorker(ctx, application.Dependances{
		BaseDeDonnees: pool,
		Journal:       logger,
	})
}

func main() {
	if err := run(); err != nil {
		slog.Error("arrêt du worker", "error", err)
		os.Exit(1)
	}
}
