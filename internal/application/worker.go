package application

import (
	"context"
	"fmt"
)

// DemarrerWorker attend l'arrêt du processus tant qu'aucun gestionnaire métier n'est enregistré.
func DemarrerWorker(ctx context.Context, dependances Dependances) error {
	if dependances.Journal == nil {
		return fmt.Errorf("le journal est requis")
	}
	dependances.Journal.Info("worker démarré; aucun gestionnaire de tâches métier n'est encore enregistré")
	<-ctx.Done()
	dependances.Journal.Info("worker arrêté")
	return nil
}
