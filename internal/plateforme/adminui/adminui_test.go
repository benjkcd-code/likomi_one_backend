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
	for _, contenu := range []string{
		"Code permanent de reconnexion",
		"Permanent et réutilisable jusqu'à son remplacement",
		"/api/v1/admin/teacher-login-codes",
		"contact: contact,",
		"http://localhost:8080",
		"const LOCAL_API =",
	} {
		if !strings.Contains(response.Body.String(), contenu) {
			t.Errorf("contenu de reconnexion permanent absent: %q", contenu)
		}
	}
	if strings.Contains(response.Body.String(), "days-reconnexion") ||
		strings.Contains(response.Body.String(), "à usage unique") ||
		strings.Contains(response.Body.String(), "onrender.com") {
		t.Fatal("la page admin ne doit pas viser Render ni présenter le code comme temporaire")
	}
}

func TestHandlerRefuseAutresMethodes(t *testing.T) {
	response := httptest.NewRecorder()
	Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/admin", nil))

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("statut attendu 405, reçu %d", response.Code)
	}
}
