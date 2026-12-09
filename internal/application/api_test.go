package application

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNouveauRouteurAPIEnregistreLaCreationDeCompte(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/accounts", nil))
	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("route de création non enregistrée: statut=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNouveauRouteurAPIEnregistreLaCreationDeCompteProfesseur(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil))
	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("route de création professeur non enregistrée: statut=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNouveauRouteurAPIEnregistreLesRoutesOTP(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/api/v1/auth/otp/send",
		"/api/v1/auth/otp/verify",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
		if response.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("route OTP %s non enregistrée: statut=%d body=%s", path, response.Code, response.Body.String())
		}
	}
}

func TestNouveauRouteurAPIExposeLaSanteSMSSansSecret(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
		SMSEnvironment:        "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/sms/health", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("état SMS sans fournisseur inattendu: statut=%d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "token") || !strings.Contains(response.Body.String(), `"environment":"test"`) {
		t.Fatalf("la réponse santé ne doit pas exposer de secret: %s", response.Body.String())
	}
}

func TestNouveauRouteurAPIMonteAdministrationUniquementEnDeveloppement(t *testing.T) {
	for _, test := range []struct {
		name        string
		environment string
		wantStatus  int
	}{
		{name: "production", environment: "production", wantStatus: http.StatusNotFound},
		{name: "environment absent", environment: "", wantStatus: http.StatusNotFound},
		{name: "development", environment: "development", wantStatus: http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			handler, err := NouveauRouteurAPI(Dependances{
				BaseDeDonnees:         pool,
				Journal:               slog.Default(),
				DelaiVerificationBase: time.Second,
				Environnement:         test.environment,
			})
			if err != nil {
				t.Fatal(err)
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin", nil))
			if response.Code != test.wantStatus {
				t.Fatalf("/admin en environnement %q: statut=%d, attendu=%d",
					test.environment, response.Code, test.wantStatus)
			}
		})
	}
}

func TestNouveauRouteurAPIProtegeLeTableauDeBordProfesseur(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/teachers/dashboard?date=2026-11-14", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("le tableau de bord doit exiger une session: statut=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNouveauRouteurAPIProtegeLaCreationDeClasse(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/teachers/classes", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("la création de classe doit exiger une session: statut=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNouveauRouteurAPIProtegeLesEtablissementsProfesseur(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		method string
	}{
		{method: http.MethodGet},
		{method: http.MethodPost},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(test.method, "/api/v1/teachers/schools", nil))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s /teachers/schools doit exiger une session: statut=%d body=%s",
				test.method, response.Code, response.Body.String())
		}
	}
}

func TestNouveauRouteurAPILimiteLesTentativesDeCreationProfesseur(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	for attempt := 0; attempt < 6; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil)
		request.RemoteAddr = "192.0.2.20:12345"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		expected := http.StatusUnsupportedMediaType
		if attempt == 5 {
			expected = http.StatusTooManyRequests
		}
		if response.Code != expected {
			t.Fatalf("tentative %d: statut=%d attendu=%d", attempt+1, response.Code, expected)
		}
	}
}

func TestNouveauRouteurAPIProtegeLesSourcesDeCours(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		DelaiRequete:          time.Minute,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		method string
		target string
	}{
		{method: http.MethodPost, target: "/api/v1/teachers/course-sources"},
		{method: http.MethodGet, target: "/api/v1/teachers/course-sources"},
		{method: http.MethodGet, target: "/api/v1/teachers/course-sources/11111111-1111-4111-8111-111111111111"},
		{method: http.MethodPatch, target: "/api/v1/teachers/course-sources/11111111-1111-4111-8111-111111111111"},
		{method: http.MethodDelete, target: "/api/v1/teachers/course-sources/11111111-1111-4111-8111-111111111111"},
		{method: http.MethodGet, target: "/api/v1/teachers/course-sources/11111111-1111-4111-8111-111111111111/file"},
		{method: http.MethodPost, target: "/api/v1/teachers/course-sources/11111111-1111-4111-8111-111111111111/extract"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(test.method, test.target, nil))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s doit exiger une session: statut=%d body=%s",
				test.method, test.target, response.Code, response.Body.String())
		}
	}
}

func TestNouveauRouteurAPIAcceptePrevolFlutterWebLocal(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler, err := NouveauRouteurAPI(Dependances{
		BaseDeDonnees:         pool,
		Journal:               slog.Default(),
		DelaiVerificationBase: time.Second,
		Environnement:         "development",
	})
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/accounts", nil)
	request.Header.Set("Origin", "http://localhost:60026")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("statut du pré-vol = %d, attendu 204", response.Code)
	}
	if response.Header().Get("Access-Control-Allow-Origin") != "http://localhost:60026" {
		t.Fatalf("origine autorisée absente: %v", response.Header())
	}
	if response.Header().Get("Access-Control-Allow-Methods") == "" || response.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Fatalf("informations CORS du pré-vol absentes: %v", response.Header())
	}
}
