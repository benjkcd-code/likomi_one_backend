package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	stdhttp "net/http"
	"strings"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type principalContextKey struct{}

func PrincipalFromContext(ctx context.Context) (application.Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(application.Principal)
	return principal, ok
}

func RequireSession(authenticator application.SessionAuthenticator, logger *slog.Logger) (func(stdhttp.Handler) stdhttp.Handler, error) {
	if authenticator == nil {
		return nil, errors.New("l'authentificateur de session est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(next stdhttp.Handler) stdhttp.Handler {
		return stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			secret, ok := bearerCredential(r)
			if !ok {
				writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
				return
			}

			principal, err := authenticator.AuthenticateSession(r.Context(), secret)
			if errors.Is(err, application.ErrUnauthenticated) {
				writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
				return
			}
			if err != nil {
				logger.Error("validation de session indisponible", "error_type", errorType(err))
				writeAuthError(w, stdhttp.StatusServiceUnavailable, "authentication_unavailable")
				return
			}
			if !principal.IsAuthenticated() {
				writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
				return
			}

			ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}, nil
}

func bearerCredential(r *stdhttp.Request) (string, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	fields := strings.Fields(values[0])
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}
	return fields[1], true
}

func writeAuthError(w stdhttp.ResponseWriter, status int, code string) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func errorType(err error) string {
	if err == nil {
		return "unknown"
	}
	return fmt.Sprintf("%T", err)
}
