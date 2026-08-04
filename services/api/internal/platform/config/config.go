package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds process configuration from environment (12-factor).
type Config struct {
	HTTPAddr         string
	DatabaseURL      string
	MigrateURL       string
	PublicAPIBase    string
	PublicPortalBase string
	PublicAppBase    string
	CORSOrigins      []string
	LogLevel         string

	JWTAccessSecret  []byte
	JWTRefreshSecret []byte
	JWTAccessTTL     time.Duration
	JWTRefreshTTL    time.Duration

	KMSMasterKey  []byte
	KMSKeyID      string
	KMSKeyVersion int

	// Fleet / Edge
	RadiusHost      string
	WGHubEndpoint   string
	WGHubPublicKey  string
	HubAgentBaseURL string
	HubAgentToken   string
	PaystackMock    bool

	// Lab seed (optional; both email+password required to run)
	SeedAdminEmail       string
	SeedAdminPassword    string
	SeedAdminOrgName     string
	SeedAdminDisplayName string
}

// Load reads SYNTROPY_* environment variables.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:         getenv("SYNTROPY_HTTP_ADDR", ":8080"),
		DatabaseURL:      os.Getenv("SYNTROPY_DATABASE_URL"),
		MigrateURL:       firstNonEmpty(os.Getenv("SYNTROPY_DATABASE_MIGRATE_URL"), os.Getenv("SYNTROPY_DATABASE_URL")),
		PublicAPIBase:    getenv("SYNTROPY_PUBLIC_API_BASE", "http://localhost:8080"),
		PublicPortalBase: getenv("SYNTROPY_PUBLIC_PORTAL_BASE", "http://localhost:3000"),
		PublicAppBase:    getenv("SYNTROPY_PUBLIC_APP_BASE", "http://localhost:3000"),
		LogLevel:         getenv("SYNTROPY_LOG_LEVEL", "info"),
		KMSKeyID:         getenv("SYNTROPY_KMS_KEY_ID", "local/dev"),
	}

	origins := getenv("SYNTROPY_CORS_ORIGINS", "http://localhost:3000")
	for _, o := range strings.Split(origins, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, o)
		}
	}

	accessTTL, err := time.ParseDuration(getenv("SYNTROPY_JWT_ACCESS_TTL", "1h"))
	if err != nil {
		return Config{}, fmt.Errorf("SYNTROPY_JWT_ACCESS_TTL: %w", err)
	}
	refreshTTL, err := time.ParseDuration(getenv("SYNTROPY_JWT_REFRESH_TTL", "168h"))
	if err != nil {
		return Config{}, fmt.Errorf("SYNTROPY_JWT_REFRESH_TTL: %w", err)
	}
	cfg.JWTAccessTTL = accessTTL
	cfg.JWTRefreshTTL = refreshTTL

	accessSecret := os.Getenv("SYNTROPY_JWT_ACCESS_SECRET")
	refreshSecret := os.Getenv("SYNTROPY_JWT_REFRESH_SECRET")
	if accessSecret == "" || refreshSecret == "" {
		return Config{}, fmt.Errorf("SYNTROPY_JWT_ACCESS_SECRET and SYNTROPY_JWT_REFRESH_SECRET are required")
	}
	if len(accessSecret) < 32 || len(refreshSecret) < 32 {
		return Config{}, fmt.Errorf("JWT secrets must be at least 32 characters")
	}
	cfg.JWTAccessSecret = []byte(accessSecret)
	cfg.JWTRefreshSecret = []byte(refreshSecret)

	keyB64 := os.Getenv("SYNTROPY_KMS_MASTER_KEY_B64")
	if keyB64 == "" {
		return Config{}, fmt.Errorf("SYNTROPY_KMS_MASTER_KEY_B64 is required")
	}
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return Config{}, fmt.Errorf("SYNTROPY_KMS_MASTER_KEY_B64: %w", err)
	}
	if len(key) != 32 {
		return Config{}, fmt.Errorf("SYNTROPY_KMS_MASTER_KEY_B64 must decode to 32 bytes, got %d", len(key))
	}
	cfg.KMSMasterKey = key

	ver, err := strconv.Atoi(getenv("SYNTROPY_KMS_KEY_VERSION", "1"))
	if err != nil || ver < 1 {
		return Config{}, fmt.Errorf("SYNTROPY_KMS_KEY_VERSION must be a positive integer")
	}
	cfg.KMSKeyVersion = ver

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("SYNTROPY_DATABASE_URL is required")
	}

	cfg.RadiusHost = getenv("SYNTROPY_RADIUS_HOST", "radius.syntropy.io")
	cfg.WGHubEndpoint = getenv("SYNTROPY_WG_HUB_ENDPOINT", "hub.syntropy.io:51820")
	cfg.WGHubPublicKey = getenv("SYNTROPY_WG_HUB_PUBLIC_KEY", "LAB_HUB_PUBLIC_KEY")
	cfg.HubAgentBaseURL = os.Getenv("SYNTROPY_HUB_AGENT_BASE_URL")
	cfg.HubAgentToken = getenv("SYNTROPY_HUB_AGENT_TOKEN", "lab-hub-token-change-me")
	cfg.PaystackMock = getenv("SYNTROPY_PAYSTACK_MOCK", "1") == "1"

	// Optional lab admin seed — leave empty in production.
	cfg.SeedAdminEmail = strings.TrimSpace(os.Getenv("SYNTROPY_SEED_ADMIN_EMAIL"))
	cfg.SeedAdminPassword = os.Getenv("SYNTROPY_SEED_ADMIN_PASSWORD")
	cfg.SeedAdminOrgName = getenv("SYNTROPY_SEED_ADMIN_ORG", "Lab WISP")
	cfg.SeedAdminDisplayName = getenv("SYNTROPY_SEED_ADMIN_NAME", "Lab Admin")

	return cfg, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
