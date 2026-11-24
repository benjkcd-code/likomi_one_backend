package serveur_http

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSanteLive(t *testing.T) {
	handler := NouveauRouteur(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("type de contenu inattendu: %s", got)
	}
	if got := strings.TrimSpace(response.Body.String()); got != `{"status":"ok"}` {
		t.Fatalf("corps inattendu: %s", got)
	}
}

func TestSanteReadyMasqueErreurDependance(t *testing.T) {
	handler := NouveauRouteur(slog.New(slog.NewTextHandler(io.Discard, nil)), func(context.Context) error {
		return errors.New("secret interne")
	})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	if strings.Contains(response.Body.String(), "secret interne") {
		t.Fatal("la réponse de santé expose une erreur interne")
	}
}

func TestSanteReadyQuandDependanceDisponible(t *testing.T) {
	handler := NouveauRouteur(slog.New(slog.NewTextHandler(io.Discard, nil)), func(context.Context) error {
		return nil
	})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestRouteurRefuseLesCheminsEtMethodesNonDeclarees(t *testing.T) {
	handler := NouveauRouteur(slog.New(slog.NewTextHandler(io.Discard, nil)), func(context.Context) error {
		return nil
	})
	tests := []struct {
		name   string
		method string
		path   string
		status int
	}{
		{name: "route identité absente", method: http.MethodGet, path: "/api/v1/identity/profile", status: http.StatusNotFound},
		{name: "méthode santé non déclarée", method: http.MethodPost, path: "/api/v1/health/live", status: http.StatusMethodNotAllowed},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.status {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.status)
			}
		})
	}
}
