package http

import (
	"encoding/json"
	stdhttp "net/http"
	"strings"
)

func NewSMSHealthHandler(configured bool, environment string) stdhttp.HandlerFunc {
	environment = strings.ToLower(strings.TrimSpace(environment))
	if environment != "test" && environment != "live" {
		environment = "test"
	}

	return func(w stdhttp.ResponseWriter, _ *stdhttp.Request) {
		status := stdhttp.StatusOK
		state := "configured"
		if !configured {
			status = stdhttp.StatusServiceUnavailable
			state = "unavailable"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":      state,
			"environment": environment,
			"delivery":    "not_checked",
		})
	}
}
