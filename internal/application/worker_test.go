package application

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestWorkerSarreteQuandLeContexteEstAnnule(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := DemarrerWorker(ctx, Dependances{
		Journal: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("DemarrerWorker() erreur inattendue: %v", err)
	}
}
