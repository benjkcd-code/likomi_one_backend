package file_attente

import (
	"context"
	"time"
)

// Tache représente un travail durable à exécuter de manière idempotente.
type Tache struct {
	ID         string
	Type       string
	ChargeJSON []byte
	Tentatives int
	Disponible time.Time
}

// DepotTaches est le port de persistance à implémenter avant l'activation des traitements.
type DepotTaches interface {
	Reclamer(ctx context.Context, maintenant time.Time, limite int) ([]Tache, error)
	Terminer(ctx context.Context, id string) error
	Reprogrammer(ctx context.Context, id string, disponible time.Time, raison string) error
}
