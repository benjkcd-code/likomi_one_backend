package serveur_http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSHandlesFlutterWebPreflightFromLocalhostDynamicPort(t *testing.T) {
	handler := CORS(CORSConfig{AllowLocalhostOrigin: true})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("le pré-vol doit être terminé par le middleware")
	}))
	request := httptest.NewRequest(http.MethodOptions, "/api/v1/accounts", nil)
	request.Header.Set("Origin", "http://localhost:60026")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("statut = %d, attendu 204", response.Code)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:60026" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, PUT, PATCH, DELETE, OPTIONS" {
		t.Fatalf("Access-Control-Allow-Methods = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Headers"); got != "Accept, Authorization, Content-Type" {
		t.Fatalf("Access-Control-Allow-Headers = %q", got)
	}
}

func TestCORSAllowsOnlyConfiguredOriginsOutsideDevelopment(t *testing.T) {
	nextCalls := 0
	handler := CORS(CORSConfig{
		AllowedOrigins: []string{"https://app.example.test"},
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalls++
		w.WriteHeader(http.StatusCreated)
	}))

	for _, test := range []struct {
		origin string
		status int
		allow  string
	}{
		{origin: "https://app.example.test", status: http.StatusCreated, allow: "https://app.example.test"},
		{origin: "http://localhost:60026", status: http.StatusCreated, allow: ""},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts", nil)
		request.Header.Set("Origin", test.origin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status || response.Header().Get("Access-Control-Allow-Origin") != test.allow {
			t.Fatalf("origine %q: statut=%d allow-origin=%q", test.origin, response.Code, response.Header().Get("Access-Control-Allow-Origin"))
		}
	}
	if nextCalls != 2 {
		t.Fatalf("appels suivants = %d, attendu 2", nextCalls)
	}
}

func TestCORSRejectsUntrustedPreflightMethodAndHeaders(t *testing.T) {
	for _, test := range []struct {
		name   string
		origin string
		method string
		header string
	}{
		{name: "origine non autorisée", origin: "https://untrusted.example.test", method: http.MethodPost},
		{name: "méthode non autorisée", origin: "http://localhost:60026", method: http.MethodTrace},
		{name: "en-tête non autorisé", origin: "http://localhost:60026", method: http.MethodPost, header: "x-untrusted"},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := CORS(CORSConfig{AllowLocalhostOrigin: true})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("un pré-vol refusé ne doit pas atteindre la route")
			}))
			request := httptest.NewRequest(http.MethodOptions, "/api/v1/accounts", nil)
			request.Header.Set("Origin", test.origin)
			request.Header.Set("Access-Control-Request-Method", test.method)
			request.Header.Set("Access-Control-Request-Headers", test.header)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("statut = %d, attendu 403", response.Code)
			}
		})
	}
}

func TestCORSAllowsActualRequestFromConfiguredLocalOrigin(t *testing.T) {
	handler := CORS(CORSConfig{AllowLocalhostOrigin: true})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts", nil)
	request.Header.Set("Origin", "http://localhost:60026")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusCreated || response.Header().Get("Access-Control-Allow-Origin") != "http://localhost:60026" {
		t.Fatalf("réponse POST CORS incorrecte: status=%d headers=%v", response.Code, response.Header())
	}
}
