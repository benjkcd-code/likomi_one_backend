package serveur_http

import (
	"net/http"
	"net/url"
	"strings"
)

type CORSConfig struct {
	AllowedOrigins       []string
	AllowLocalhostOrigin bool
}

func CORS(config CORSConfig) func(http.Handler) http.Handler {
	allowedOrigins := make(map[string]struct{}, len(config.AllowedOrigins))
	for _, origin := range config.AllowedOrigins {
		allowedOrigins[strings.TrimSpace(origin)] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			allowed := originAllowed(origin, allowedOrigins, config.AllowLocalhostOrigin)
			if origin != "" {
				w.Header().Add("Vary", "Origin")
			}
			if !allowed {
				if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
					http.Error(w, "CORS origin not allowed", http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("Access-Control-Allow-Origin", origin)
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				if !corsMethodAllowed(r.Header.Get("Access-Control-Request-Method")) ||
					!corsHeadersAllowed(r.Header.Get("Access-Control-Request-Headers")) {
					http.Error(w, "CORS preflight not allowed", http.StatusForbidden)
					return
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func originAllowed(origin string, exact map[string]struct{}, allowLocalhost bool) bool {
	if origin == "" || origin == "null" {
		return false
	}
	if _, ok := exact[origin]; ok {
		return true
	}
	if !allowLocalhost {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	if parsed.Scheme != "http" {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return parsed.Port() == "" || validPort(parsed.Port())
	default:
		return false
	}
}

func validPort(port string) bool {
	for _, digit := range port {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return port != ""
}

func corsMethodAllowed(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return true
	default:
		return false
	}
}

func corsHeadersAllowed(headers string) bool {
	for _, header := range strings.Split(headers, ",") {
		switch strings.ToLower(strings.TrimSpace(header)) {
		case "", "accept", "authorization", "content-type":
		default:
			return false
		}
	}
	return true
}
