package adminui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerSertLaPage(t *testing.T) {
	response := httptest.NewRecorder()
	Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("statut attendu 200, reçu %d", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
		t.Fatalf("Content-Type inattendu: %q", contentType)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("la page doit être servie sans cache")
	}
	if !strings.Contains(response.Body.String(), "Administration — codes professeurs") {
		t.Fatalf("contenu de la page inattendu")
	}
}

func TestHandlerRefuseAutresMethodes(t *testing.T) {
	response := httptest.NewRecorder()
	Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/admin", nil))

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("statut attendu 405, reçu %d", response.Code)
	}
}
