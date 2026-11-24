package stockage

import (
	"context"
	"io"
	"time"
)

// Fichier décrit les métadonnées nécessaires au transfert d'un fichier.
type Fichier struct {
	Cle          string
	Nom          string
	TypeMIME     string
	TailleOctets int64
}

// Stockage est le port à implémenter par un stockage privé (objet ou équivalent).
// Les URL temporaires et les règles d'accès doivent être fournies par l'adaptateur concret.
type Stockage interface {
	Enregistrer(ctx context.Context, fichier Fichier, contenu io.Reader) error
	Ouvrir(ctx context.Context, cle string) (io.ReadCloser, error)
	Supprimer(ctx context.Context, cle string) error
	URLTemporaire(ctx context.Context, cle string, duree time.Duration) (string, error)
}
