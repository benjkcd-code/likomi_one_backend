package configuration

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Configuration contient les paramètres partagés par les processus API et worker.
type Configuration struct {
	Environment           string
	AppName               string
	CORSAllowedOrigins    []string
	TrustProxyHeaders     bool
	HTTPHost              string
	HTTPPort              int
	DatabaseURL           string
	DatabaseMaxConns      int32
	DatabaseMinConns      int32
	HTTPReadTimeout       time.Duration
	HTTPWriteTimeout      time.Duration
	HTTPIdleTimeout       time.Duration
	HTTPShutdownTimeout   time.Duration
	HTTPRequestTimeout    time.Duration
	DatabaseHealthTimeout time.Duration

	// Mistral OCR : la clé reste côté serveur et n'est jamais renvoyée au client.
	MistralAPIKey      string
	MistralOCRModel    string
	MistralOCRBaseURL  string
	MistralOCRTimeout  time.Duration
	MistralOCRMaxPDF   int64
	MistralOCRMaxImage int64
	MistralOCRImages   bool

	StorageURL              string
	StorageKey              string
	RealtimeKey             string
	StorageBucket           string
	StorageClassFilesBucket string
	StorageSignedURLTTL     time.Duration
	StorageMaxUpload        int64
	ESMSAPIURL              string
	ESMSToken               string
	ESMSEnvironment         string
	ESMSSenderID            string
	OTPHashSecret           []byte
	OTPLength               int
	OTPExpiration           time.Duration
	OTPMaxAttempts          int
	LogLevel                string
}

// Charger lit les variables d'environnement et valide les paramètres techniques.
func Charger() (Configuration, error) {
	portVariable := "HTTP_PORT"
	if _, ok := os.LookupEnv(portVariable); !ok {
		portVariable = "PORT"
	}
	port, err := intEnv(portVariable, 8080)
	if err != nil || port < 1 || port > 65535 {
		return Configuration{}, fmt.Errorf("HTTP_PORT ou PORT doit être un entier entre 1 et 65535")
	}

	maxConns, err := int32Env("DB_MAX_CONNECTIONS", 20)
	if err != nil || maxConns < 1 {
		return Configuration{}, fmt.Errorf("DB_MAX_CONNECTIONS doit être un entier positif")
	}
	minConns, err := int32Env("DB_MIN_CONNECTIONS", 2)
	if err != nil || minConns < 0 || minConns > maxConns {
		return Configuration{}, fmt.Errorf("DB_MIN_CONNECTIONS doit être compris entre 0 et DB_MAX_CONNECTIONS")
	}

	trustProxyHeaders, err := boolEnv("TRUST_PROXY_HEADERS", false)
	if err != nil {
		return Configuration{}, err
	}

	cfg := Configuration{
		// Fail closed: an omitted APP_ENV must never enable development-only
		// unauthenticated administration routes.
		Environment:             stringEnv("APP_ENV", "production"),
		AppName:                 stringEnv("APP_NAME", "likomi-one-backend"),
		CORSAllowedOrigins:      splitListEnv("CORS_ALLOWED_ORIGINS"),
		TrustProxyHeaders:       trustProxyHeaders,
		HTTPHost:                stringEnv("HTTP_HOST", "0.0.0.0"),
		HTTPPort:                port,
		DatabaseURL:             stringEnv("DATABASE_URL", "postgres://likomi:likomi@localhost:5432/likomi_one?sslmode=disable"),
		DatabaseMaxConns:        maxConns,
		DatabaseMinConns:        minConns,
		MistralAPIKey:           strings.TrimSpace(os.Getenv("MISTRAL_API_KEY")),
		MistralOCRModel:         stringEnv("MISTRAL_OCR_MODEL", "mistral-ocr-latest"),
		MistralOCRBaseURL:       stringEnv("MISTRAL_OCR_BASE_URL", "https://api.mistral.ai"),
		StorageURL:              strings.TrimSpace(os.Getenv("SUPABASE_URL")),
		StorageKey:              strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		RealtimeKey:             strings.TrimSpace(os.Getenv("SUPABASE_REALTIME_KEY")),
		StorageBucket:           stringEnv("SUPABASE_STORAGE_BUCKET", "sac"),
		StorageClassFilesBucket: stringEnv("SUPABASE_CLASS_FILES_BUCKET", "emplois_du_temps"),
		ESMSAPIURL:              strings.TrimSpace(stringEnv("ESMS_API_URL", "https://sms.esmsafrica.io")),
		ESMSToken:               strings.TrimSpace(os.Getenv("ESMS_TOKEN")),
		ESMSEnvironment:         strings.ToLower(strings.TrimSpace(stringEnv("ESMS_ENVIRONMENT", "test"))),
		ESMSSenderID:            strings.TrimSpace(stringEnv("ESMS_SENDER_ID", "eSMSAfrica")),
		LogLevel:                stringEnv("LOG_LEVEL", "info"),
	}

	if cfg.Environment == "" {
		return Configuration{}, fmt.Errorf("APP_ENV ne peut pas être vide")
	}
	if (cfg.StorageURL == "") != (cfg.StorageKey == "") {
		return Configuration{}, fmt.Errorf("SUPABASE_URL et SUPABASE_SERVICE_ROLE_KEY doivent être définis ensemble")
	}
	if cfg.RealtimeKey == "" {
		cfg.RealtimeKey = cfg.StorageKey
	}
	if cfg.ESMSEnvironment != "test" && cfg.ESMSEnvironment != "live" {
		return Configuration{}, fmt.Errorf("ESMS_ENVIRONMENT doit être test ou live")
	}
	if cfg.ESMSEnvironment == "live" && cfg.Environment != "production" {
		return Configuration{}, fmt.Errorf("ESMS_ENVIRONMENT=live exige APP_ENV=production")
	}
	parsedESMSURL, err := url.Parse(cfg.ESMSAPIURL)
	if err != nil || parsedESMSURL.Scheme != "https" || parsedESMSURL.Hostname() != "sms.esmsafrica.io" ||
		parsedESMSURL.User != nil || parsedESMSURL.RawQuery != "" || parsedESMSURL.Fragment != "" ||
		(parsedESMSURL.Path != "" && parsedESMSURL.Path != "/") {
		return Configuration{}, fmt.Errorf("ESMS_API_URL doit être https://sms.esmsafrica.io")
	}
	if cfg.ESMSToken != "" {
		switch {
		case cfg.ESMSEnvironment == "test" && !strings.HasPrefix(cfg.ESMSToken, "esms_test_"):
			return Configuration{}, fmt.Errorf("ESMS_TOKEN doit commencer par esms_test_ en environnement test")
		case cfg.ESMSEnvironment == "live" && !strings.HasPrefix(cfg.ESMSToken, "esms_live_"):
			return Configuration{}, fmt.Errorf("ESMS_TOKEN doit commencer par esms_live_ en environnement live")
		}
	}
	if cfg.ESMSSenderID == "" {
		return Configuration{}, fmt.Errorf("ESMS_SENDER_ID ne peut pas être vide")
	}
	if secret := strings.TrimSpace(os.Getenv("OTP_HASH_SECRET")); secret != "" {
		decoded, decodeErr := hex.DecodeString(secret)
		if decodeErr != nil || len(decoded) < 32 {
			return Configuration{}, fmt.Errorf("OTP_HASH_SECRET doit contenir au moins 32 octets encodés en hexadécimal")
		}
		cfg.OTPHashSecret = decoded
	}
	if cfg.ESMSToken != "" && len(cfg.OTPHashSecret) < 32 {
		return Configuration{}, fmt.Errorf("OTP_HASH_SECRET est requis avec ESMS_TOKEN et doit contenir au moins 32 octets")
	}
	if cfg.OTPLength, err = intEnv("OTP_LENGTH", 6); err != nil || cfg.OTPLength != 6 {
		return Configuration{}, fmt.Errorf("OTP_LENGTH doit être égal à 6")
	}
	if cfg.OTPExpiration, err = durationEnv("OTP_EXPIRATION", 5*time.Minute); err != nil {
		return Configuration{}, err
	}
	if cfg.OTPExpiration != 5*time.Minute {
		return Configuration{}, fmt.Errorf("OTP_EXPIRATION doit être égal à 5m")
	}
	if cfg.OTPMaxAttempts, err = intEnv("OTP_MAX_ATTEMPTS", 5); err != nil ||
		cfg.OTPMaxAttempts < 1 || cfg.OTPMaxAttempts > 5 {
		return Configuration{}, fmt.Errorf("OTP_MAX_ATTEMPTS doit être compris entre 1 et 5")
	}
	if cfg.StorageBucket == "" {
		return Configuration{}, fmt.Errorf("SUPABASE_STORAGE_BUCKET ne peut pas être vide")
	}
	if cfg.StorageClassFilesBucket == "" {
		return Configuration{}, fmt.Errorf("SUPABASE_CLASS_FILES_BUCKET ne peut pas être vide")
	}
	if cfg.StorageClassFilesBucket == cfg.StorageBucket {
		return Configuration{}, fmt.Errorf("SUPABASE_CLASS_FILES_BUCKET doit être distinct de SUPABASE_STORAGE_BUCKET")
	}
	if cfg.StorageURL != "" {
		parsed, err := url.Parse(cfg.StorageURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return Configuration{}, fmt.Errorf("SUPABASE_URL doit être une URL http(s) valide")
		}
	}
	uploadLimit, err := int64Env("SUPABASE_MAX_UPLOAD_BYTES", 20<<20)
	if err != nil || uploadLimit < 1 {
		return Configuration{}, fmt.Errorf("SUPABASE_MAX_UPLOAD_BYTES doit être un entier positif")
	}
	cfg.StorageMaxUpload = uploadLimit
	if cfg.StorageSignedURLTTL, err = durationEnv("SUPABASE_SIGNED_URL_TTL", time.Hour); err != nil {
		return Configuration{}, err
	}

	if cfg.HTTPHost == "" {
		return Configuration{}, fmt.Errorf("HTTP_HOST ne peut pas être vide")
	}
	if cfg.DatabaseURL == "" {
		return Configuration{}, fmt.Errorf("DATABASE_URL ne peut pas être vide")
	}
	switch cfg.LogLevel {
	case "debug", "info", "warn", "warning", "error":
	default:
		return Configuration{}, fmt.Errorf("LOG_LEVEL doit être debug, info, warn ou error")
	}

	if cfg.HTTPReadTimeout, err = durationEnv("HTTP_READ_TIMEOUT", 10*time.Second); err != nil {
		return Configuration{}, err
	}
	if cfg.HTTPWriteTimeout, err = durationEnv("HTTP_WRITE_TIMEOUT", 60*time.Second); err != nil {
		return Configuration{}, err
	}
	if cfg.HTTPRequestTimeout, err = durationEnv("HTTP_REQUEST_TIMEOUT", 55*time.Second); err != nil {
		return Configuration{}, err
	}
	if cfg.HTTPRequestTimeout >= cfg.HTTPWriteTimeout {
		return Configuration{}, fmt.Errorf("HTTP_REQUEST_TIMEOUT doit être inférieur à HTTP_WRITE_TIMEOUT")
	}
	if cfg.MistralOCRTimeout, err = durationEnv("MISTRAL_OCR_TIMEOUT", 45*time.Second); err != nil {
		return Configuration{}, err
	}
	if cfg.MistralOCRTimeout >= cfg.HTTPRequestTimeout {
		return Configuration{}, fmt.Errorf("MISTRAL_OCR_TIMEOUT doit être inférieur à HTTP_REQUEST_TIMEOUT")
	}
	if cfg.MistralOCRImages, err = boolEnv("MISTRAL_OCR_INCLUDE_IMAGES", true); err != nil {
		return Configuration{}, err
	}
	if cfg.MistralOCRMaxPDF, err = int64Env("MISTRAL_OCR_MAX_PDF_BYTES", 20<<20); err != nil || cfg.MistralOCRMaxPDF < 1 {
		return Configuration{}, fmt.Errorf("MISTRAL_OCR_MAX_PDF_BYTES doit être un entier positif")
	}
	if cfg.MistralOCRMaxImage, err = int64Env("MISTRAL_OCR_MAX_IMAGE_BYTES", 10<<20); err != nil || cfg.MistralOCRMaxImage < 1 {
		return Configuration{}, fmt.Errorf("MISTRAL_OCR_MAX_IMAGE_BYTES doit être un entier positif")
	}
	if strings.TrimSpace(cfg.MistralOCRModel) == "" {
		return Configuration{}, fmt.Errorf("MISTRAL_OCR_MODEL ne peut pas être vide")
	}
	if parsed, err := url.Parse(strings.TrimSpace(cfg.MistralOCRBaseURL)); err != nil ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return Configuration{}, fmt.Errorf("MISTRAL_OCR_BASE_URL doit être une URL http(s) valide")
	}
	if cfg.HTTPIdleTimeout, err = durationEnv("HTTP_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return Configuration{}, err
	}
	if cfg.HTTPShutdownTimeout, err = durationEnv("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return Configuration{}, err
	}
	if cfg.DatabaseHealthTimeout, err = durationEnv("DB_HEALTH_TIMEOUT", 2*time.Second); err != nil {
		return Configuration{}, err
	}

	return cfg, nil
}

// StockageActif indique si Supabase Storage est configuré.
func (c Configuration) StockageActif() bool {
	return c.StorageURL != "" && c.StorageKey != ""
}

// RealtimeActif indique si Supabase Realtime peut recevoir les événements.
func (c Configuration) RealtimeActif() bool {
	return c.StorageURL != "" && c.RealtimeKey != ""
}

// ExtractionActive indique si l'extraction OCR Mistral est configurée. Sans
// clé, l'API démarre normalement mais les routes d'extraction répondent 503.
func (c Configuration) ExtractionActive() bool {
	return c.MistralAPIKey != ""
}

// HTTPAddress retourne l'adresse d'écoute du serveur.
func (c Configuration) HTTPAddress() string {
	return fmt.Sprintf("%s:%d", c.HTTPHost, c.HTTPPort)
}

func stringEnv(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}

func splitListEnv(name string) []string {
	value := os.Getenv(name)
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		if origin := strings.TrimSpace(part); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

func boolEnv(name string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s doit être true ou false", name)
	}
	return parsed, nil
}

func intEnv(name string, fallback int) (int, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s invalide: %w", name, err)
	}
	return parsed, nil
}

func int32Env(name string, fallback int32) (int32, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s invalide: %w", name, err)
	}
	return int32(parsed), nil
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s doit être une durée positive, par exemple 10s", name)
	}
	return parsed, nil
}

func int64Env(name string, fallback int64) (int64, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s invalide: %w", name, err)
	}
	return parsed, nil
}
