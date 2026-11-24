package serveur_http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// VerifierDependances vérifie que les dépendances indispensables sont utilisables.
type VerifierDependances func(context.Context) error

// Option configure le routeur partagé.
type Option func(*optionsRouteur)

type optionsRouteur struct {
	delaiRequete time.Duration
	cors         *CORSConfig
}

// AvecDelaiRequete borne le temps d'exécution d'un handler. Il doit rester
// inférieur au délai d'écriture du serveur HTTP.
func AvecDelaiRequete(delai time.Duration) Option {
	return func(options *optionsRouteur) {
		if delai > 0 {
			options.delaiRequete = delai
		}
	}
}

// AvecCORS active le middleware CORS du routeur.
func AvecCORS(config CORSConfig) Option {
	return func(options *optionsRouteur) {
		options.cors = &config
	}
}

// NouveauRouteur construit le routeur versionné et ses endpoints techniques de santé.
func NouveauRouteur(logger *slog.Logger, verifier VerifierDependances, options ...Option) *chi.Mux {
	if logger == nil {
		logger = slog.Default()
	}
	config := optionsRouteur{delaiRequete: 15 * time.Second}
	for _, option := range options {
		option(&config)
	}

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.Recoverer)
	router.Use(middleware.Timeout(config.delaiRequete))
	router.Use(journaliserRequete(logger))
	if config.cors != nil {
		router.Use(CORS(*config.cors))
	}

	router.Get("/api/v1/health/live", func(w http.ResponseWriter, _ *http.Request) {
		repondreJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/api/v1/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if verifier == nil {
			logger.Error("vérification de disponibilité non configurée")
			repondreJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		if verifier(r.Context()) != nil {
			logger.Warn("une dépendance indispensable est indisponible")
			repondreJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
			return
		}
		repondreJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	return router
}

func repondreJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("écrire la réponse JSON", "error", err)
	}
}

func journaliserRequete(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			recorder := &reponseEnregistree{ResponseWriter: w, status: http.StatusOK}
			started := time.Now()
			next.ServeHTTP(recorder, r)

			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			logger.Info("requête HTTP",
				"method", r.Method,
				"route", route,
				"status", recorder.status,
				"duration", time.Since(started),
			)
		})
	}
}

type reponseEnregistree struct {
	http.ResponseWriter
	status int
}

func (w *reponseEnregistree) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
