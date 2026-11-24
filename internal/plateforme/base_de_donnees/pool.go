package base_de_donnees

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amarie/likomi-one-backend/internal/plateforme/configuration"
)

// NouveauPool configure un pool PostgreSQL pgx sans bloquer le démarrage sur un ping réseau.
func NouveauPool(ctx context.Context, cfg configuration.Configuration) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("analyser DATABASE_URL: %w", err)
	}

	poolConfig.MaxConns = cfg.DatabaseMaxConns
	poolConfig.MinConns = cfg.DatabaseMinConns

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("créer le pool PostgreSQL: %w", err)
	}
	return pool, nil
}
