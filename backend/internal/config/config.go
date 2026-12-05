package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultDevJWTSecret     = "eepaper-dev-hmac-secret-change-in-prod-2026"
	exampleEnvJWTSecret     = "change-this-in-production-to-a-long-random-secret-key-2026"
	defaultDevWebhookSecret = "eepaper-bridge-secret-2026"
)

// Config holds runtime configuration for the ee-paper monolith.
// Every sensitive setting supports:
//  1. Direct OS / systemd environment variables (e.g. JWT_SECRET)
//  2. File-mounted secrets via *_FILE (e.g. JWT_SECRET_FILE for systemd LoadCredential / Cloud Secret Manager / Docker secrets)
//  3. Local .env file fallback
type Config struct {
	AppEnv             string
	Port               string
	DataDir            string
	StorageDir         string
	DBPath             string
	MemLimitMB         int64
	JWTSecret          string
	PublicBaseURL      string
	PlatformDomain     string
	CORSAllowedOrigins []string
	TrustProxyHeaders  bool
	AutoTLS            bool
	ACMEEmail          string
	SuperAdminUser     string
	SuperAdminPassword string
	VisionOCRURL       string
	VisionOCRKey       string
	VisionModel        string

	// WhatsApp Zero-Touch Publishing Config
	DefaultTimezone       string
	WhatsAppVerifyToken   string
	WhatsAppAppSecret     string
	WhatsAppAccessToken   string
	WhatsAppPhoneNumberID string
	WhatsAppWebhookToken  string
}

// Load reads environment variables, *_FILE secret mounts, and optional .env file with Free-Tier VM safe defaults.
func Load() Config {
	loadDotEnv(".env")

	appEnv := strings.ToLower(getEnv("APP_ENV", "development"))
	dataDir := getEnv("DATA_DIR", "./data")
	memMB, err := strconv.ParseInt(getEnv("MEM_LIMIT_MB", "450"), 10, 64)
	if err != nil || memMB < 128 {
		memMB = 450
	}

	var corsOrigins []string
	for _, raw := range strings.Split(getEnv("CORS_ALLOWED_ORIGINS", ""), ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			corsOrigins = append(corsOrigins, strings.TrimRight(trimmed, "/"))
		}
	}

	defaultJWT := defaultDevJWTSecret
	defaultBridge := defaultDevWebhookSecret
	if appEnv == "production" || appEnv == "prod" {
		defaultJWT = ""
		defaultBridge = ""
	}

	return Config{
		AppEnv:                appEnv,
		Port:                  getEnv("PORT", "8080"),
		DataDir:               dataDir,
		StorageDir:            filepath.Join(dataDir, "storage"),
		DBPath:                filepath.Join(dataDir, "ee-paper.db"),
		MemLimitMB:            memMB,
		JWTSecret:             getSecretOrEnv("JWT_SECRET", defaultJWT),
		PublicBaseURL:         strings.TrimRight(getEnv("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		PlatformDomain:        strings.ToLower(strings.TrimSpace(getEnv("PLATFORM_DOMAIN", ""))),
		CORSAllowedOrigins:    corsOrigins,
		TrustProxyHeaders:     strings.EqualFold(getEnv("TRUST_PROXY_HEADERS", "false"), "true"),
		AutoTLS:               strings.EqualFold(getEnv("AUTO_TLS", "false"), "true"),
		ACMEEmail:             getEnv("ACME_EMAIL", ""),
		SuperAdminUser:        getEnv("SUPERADMIN_USER", "superadmin"),
		SuperAdminPassword:    getSecretOrEnv("SUPERADMIN_PASSWORD", ""),
		VisionOCRURL:          getEnv("VISION_OCR_URL", ""),
		VisionOCRKey:          getSecretOrEnv("VISION_OCR_API_KEY", ""),
		VisionModel:           getEnv("VISION_OCR_MODEL", "gemini-2.5-flash"),
		DefaultTimezone:       getEnv("DEFAULT_TIMEZONE", "Asia/Kolkata"),
		WhatsAppVerifyToken:   getSecretOrEnv("WHATSAPP_VERIFY_TOKEN", "eepaper-wa-verify-2026"),
		WhatsAppAppSecret:     getSecretOrEnv("WHATSAPP_APP_SECRET", ""),
		WhatsAppAccessToken:   getSecretOrEnv("WHATSAPP_ACCESS_TOKEN", ""),
		WhatsAppPhoneNumberID: getEnv("WHATSAPP_PHONE_NUMBER_ID", ""),
		WhatsAppWebhookToken:  getSecretOrEnv("WHATSAPP_WEBHOOK_TOKEN", defaultBridge),
	}
}

// IsProd returns true when running in hardened production mode (APP_ENV=production).
func (c Config) IsProd() bool {
	return c.AppEnv == "production" || c.AppEnv == "prod"
}

// ValidateForStartup enforces strict secret hygiene when APP_ENV=production.
func (c Config) ValidateForStartup() error {
	if !c.IsProd() {
		return nil
	}
	if len(c.JWTSecret) < 32 || c.JWTSecret == defaultDevJWTSecret || c.JWTSecret == exampleEnvJWTSecret {
		return errors.New("APP_ENV=production requires a strong random JWT_SECRET (or JWT_SECRET_FILE) of at least 32 characters")
	}
	if c.WhatsAppWebhookToken == defaultDevWebhookSecret {
		return errors.New("APP_ENV=production forbids the example WHATSAPP_WEBHOOK_TOKEN; set a random secret or leave empty to disable bridge ingest")
	}
	if c.AutoTLS && strings.TrimSpace(c.ACMEEmail) == "" {
		return fmt.Errorf("AUTO_TLS=true in production requires ACME_EMAIL to be set")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// getSecretOrEnv resolves KEY from OS env first, then reads KEY_FILE if set (supporting systemd LoadCredential,
// Cloud Secret Manager tmpfs mounts, and container secrets), otherwise returns fallback.
func getSecretOrEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	if filePath := strings.TrimSpace(os.Getenv(key + "_FILE")); filePath != "" {
		if b, err := os.ReadFile(filePath); err == nil {
			if trimmed := strings.TrimSpace(string(b)); trimmed != "" {
				return trimmed
			}
		}
	}
	return fallback
}

func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
