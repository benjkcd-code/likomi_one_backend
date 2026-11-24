// Package adminui sert la page d'administration intégrée des codes professeurs.
//
// La page n'est montée que par la composition de l'API et seulement en
// développement : elle permet d'émettre des codes sans authentification.
package adminui

import (
	_ "embed"
	"net/http"
)

//go:embed page.html
var page []byte

// Handler renvoie la page HTML d'administration, sans cache.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "méthode non autorisée", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; "+
				"img-src 'self' data:; connect-src 'self' http://localhost:* http://127.0.0.1:*")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(page)
	})
}
