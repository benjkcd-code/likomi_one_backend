package configuration

import (
	"os"
	"testing"
	"time"
)

func setESMSConfigurationDefaults(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("ESMS_API_URL", "https://sms.esmsafrica.io")
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("ESMS_SENDER_ID", "eSMSAfrica")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("OTP_LENGTH", "6")
	t.Setenv("OTP_EXPIRATION", "5m")
	t.Setenv("OTP_MAX_ATTEMPTS", "5")
}

func TestChargerValeursParDefaut(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_NAME", "likomi-one-backend")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.test, https://admin.example.test")
	t.Setenv("HTTP_HOST", "0.0.0.0")
	t.Setenv("HTTP_PORT", "8080")
	t.Setenv("DATABASE_URL", "postgres://likomi:likomi@localhost:5432/likomi_one?sslmode=disable")
	t.Setenv("DB_MAX_CONNECTIONS", "20")
	t.Setenv("DB_MIN_CONNECTIONS", "2")
	t.Setenv("HTTP_READ_TIMEOUT", "10s")
	t.Setenv("HTTP_WRITE_TIMEOUT", "60s")
	t.Setenv("HTTP_REQUEST_TIMEOUT", "55s")
	t.Setenv("HTTP_IDLE_TIMEOUT", "60s")
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "10s")
	t.Setenv("DB_HEALTH_TIMEOUT", "2s")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("TRUST_PROXY_HEADERS", "false")

	cfg, err := Charger()
	if err != nil {
		t.Fatalf("Charger() erreur inattendue: %v", err)
	}
	if cfg.HTTPAddress() != "0.0.0.0:8080" {
		t.Fatalf("adresse inattendue: %s", cfg.HTTPAddress())
	}
	if cfg.StorageBucket != "sac" || cfg.StorageClassFilesBucket != "emplois_du_temps" {
		t.Fatalf(
			"buckets de stockage inattendus: sac=%q classe=%q",
			cfg.StorageBucket,
			cfg.StorageClassFilesBucket,
		)
	}
	if cfg.DatabaseMaxConns != 20 || cfg.DatabaseMinConns != 2 {
		t.Fatalf("limites PostgreSQL inattendues: max=%d min=%d", cfg.DatabaseMaxConns, cfg.DatabaseMinConns)
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[0] != "https://app.example.test" {
		t.Fatalf("origines CORS inattendues: %v", cfg.CORSAllowedOrigins)
	}
	if cfg.HTTPReadTimeout != 10*time.Second {
		t.Fatalf("timeout de lecture inattendu: %s", cfg.HTTPReadTimeout)
	}
	if cfg.TrustProxyHeaders {
		t.Fatal("les en-têtes proxy ne doivent pas être approuvés par défaut")
	}

}

func TestChargerUtilisePORTQuandHTTP_PORTEstAbsent(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("HTTP_PORT", "")
	if err := os.Unsetenv("HTTP_PORT"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PORT", "10000")

	cfg, err := Charger()
	if err != nil {
		t.Fatalf("Charger() erreur inattendue: %v", err)
	}
	if cfg.HTTPAddress() != "0.0.0.0:10000" {
		t.Fatalf("adresse inattendue: %s", cfg.HTTPAddress())
	}
}

func TestChargerSansAPPENVChoisitUnEnvironnementSecurise(t *testing.T) {
	setESMSConfigurationDefaults(t)
	previous, existed := os.LookupEnv("APP_ENV")
	if err := os.Unsetenv("APP_ENV"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("APP_ENV", previous)
		} else {
			_ = os.Unsetenv("APP_ENV")
		}
	})
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")

	cfg, err := Charger()
	if err != nil {
		t.Fatalf("Charger() erreur inattendue: %v", err)
	}
	if cfg.Environment != "production" {
		t.Fatalf("environnement par défaut non sécurisé: %q", cfg.Environment)
	}
}

func TestChargerRejetteLesBucketsIdentiques(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("SUPABASE_STORAGE_BUCKET", "same")
	t.Setenv("SUPABASE_CLASS_FILES_BUCKET", "same")

	if _, err := Charger(); err == nil {
		t.Fatal("Charger() devait rejeter des buckets identiques")
	}
}

func TestChargerSansListeOriginesCORS(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	cfg, err := Charger()
	if err != nil {
		t.Fatalf("Charger() erreur inattendue: %v", err)
	}
	if len(cfg.CORSAllowedOrigins) != 0 {
		t.Fatalf("des origines CORS ne devraient pas être configurées: %v", cfg.CORSAllowedOrigins)
	}
}

func TestChargerRejetteUneLimiteDePoolInvalide(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_MAX_CONNECTIONS", "2")
	t.Setenv("DB_MIN_CONNECTIONS", "3")

	if _, err := Charger(); err == nil {
		t.Fatal("Charger() devait rejeter DB_MIN_CONNECTIONS supérieur au maximum")
	}
}

func TestChargerRejetteUnNiveauDeJournalInconnu(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("LOG_LEVEL", "verbose")

	if _, err := Charger(); err == nil {
		t.Fatal("Charger() devait rejeter le niveau de journal inconnu")
	}
}

func TestChargerRejetteUneConfigurationProxyInvalide(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("ESMS_TOKEN", "")
	t.Setenv("OTP_HASH_SECRET", "")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("TRUST_PROXY_HEADERS", "oui")
	if _, err := Charger(); err == nil {
		t.Fatal("Charger() devait rejeter TRUST_PROXY_HEADERS invalide")
	}
}

func TestChargerRefuseUneCleLiveEnModeTest(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("ESMS_TOKEN", "esms_live_placeholder")
	t.Setenv("OTP_HASH_SECRET", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if _, err := Charger(); err == nil {
		t.Fatal("une clé LIVE ne doit pas être acceptée en environnement test")
	}
}

func TestChargerRefuseLiveHorsProduction(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("ESMS_ENVIRONMENT", "live")
	t.Setenv("ESMS_TOKEN", "esms_live_placeholder")
	t.Setenv("OTP_HASH_SECRET", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if _, err := Charger(); err == nil {
		t.Fatal("le mode LIVE ne doit pas être activable en développement")
	}
}

func TestChargerValideUneConfigurationOtpTest(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("ESMS_ENVIRONMENT", "test")
	t.Setenv("ESMS_TOKEN", "esms_test_placeholder")
	t.Setenv("OTP_HASH_SECRET", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	t.Setenv("OTP_LENGTH", "6")
	t.Setenv("OTP_EXPIRATION", "5m")
	t.Setenv("OTP_MAX_ATTEMPTS", "5")

	cfg, err := Charger()
	if err != nil {
		t.Fatalf("configuration Sandbox refusée: %v", err)
	}

	if cfg.OTPLength != 6 || cfg.OTPExpiration != 5*time.Minute || cfg.OTPMaxAttempts != 5 {
		t.Fatalf("paramètres OTP inattendus: longueur=%d expiration=%s tentatives=%d",
			cfg.OTPLength, cfg.OTPExpiration, cfg.OTPMaxAttempts)
	}
}

func TestChargerRefuseUneExpirationOtpDifferenteDeCinqMinutes(t *testing.T) {
	setESMSConfigurationDefaults(t)
	t.Setenv("OTP_EXPIRATION", "10m")
	if _, err := Charger(); err == nil {
		t.Fatal("une expiration OTP différente de cinq minutes doit être refusée")
	}
}
