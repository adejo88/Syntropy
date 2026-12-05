package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds process configuration from environment (12-factor).
type Config struct {
	CustomerTrustedProxyCIDRs string
	HTTPAddr                  string
	DatabaseURL               string
	MigrateURL                string
	PublicAPIBase             string
	PublicPortalBase          string
	PublicAppBase             string
	CORSOrigins               []string
	// AdminOrigins are the exact browser origins of the platform host
	// (SYNTROPY_ADMIN_ORIGINS, default https://admin.syntropy.com.ng). plat is
	// minted and the refresh cookie set only for these.
	AdminOrigins []string
	// TrustedProxyCIDRs are the reverse proxies (edge, Next.js /v1 proxy) whose
	// X-Forwarded-For is believed (SYNTROPY_TRUSTED_PROXY_CIDRS). Empty trusts none.
	TrustedProxyCIDRs string
	LogLevel          string

	JWTAccessSecret  []byte
	JWTRefreshSecret []byte
	JWTAccessTTL     time.Duration
	JWTRefreshTTL    time.Duration
	JWTIssuer        string
	JWTAudience      string

	KMSMasterKey  []byte
	KMSKeyID      string
	KMSKeyVersion int

	// Fleet / Edge
	RadiusHost       string
	RadiusAuthPort   int
	RadiusAcctPort   int
	WGHubEndpoint    string
	WGHubPublicKey   string
	HubAgentBaseURL  string
	HubAgentToken    string
	PaystackMock     bool
	CommsMock        bool
	DocsPublic       bool
	WorkerHealthAddr string
	RadiusSecret     string // platform RADIUS packet secret (CGNAT catch-all)

	// Public host for org network profiles (VPS IP or DNS)
	PublicHost string
	WGSubnet   string
	// WGHubAddress overrides the derived hub tunnel IP (subnet base + ".1").
	WGHubAddress string
	// SyslogEnable gates the router remote-syslog emit (RB-07): set only when
	// a syslog sink listens on the hub's WireGuard interface.
	SyslogEnable bool

	// Strict: org inventory ready requires public host + WG pubkey
	ProvisionStrict bool
	// Lab: allow bootstrap without ready org_network_profiles
	BootstrapAllowEnvFallback bool

	// AllowSignup gates self-serve tenant creation (POST /v1/onboarding/organizations).
	// Defaults open on a lab host and closed wherever ProductionLocked applies;
	// SYNTROPY_ALLOW_SIGNUP=1|0 overrides either direction explicitly.
	AllowSignup bool

	// AllowRegistration mounts the public "Register your company" application
	// routes (/v1/public/registrations*). An application is reviewed by a
	// platform superadmin before any org exists, so this is separate from
	// AllowSignup and defaults off everywhere (SYNTROPY_ALLOW_REGISTRATION=1).
	AllowRegistration bool
	// Optional Cloudflare Turnstile on the registration form. Both keys must be
	// set; the secret never leaves the API.
	TurnstileSiteKey   string
	TurnstileSecret    string
	TurnstileHostnames []string
	// Links shown next to the registration consent checkbox.
	PrivacyURL string
	TermsURL   string

	// Lab seed (optional; both email+password required — empty = no seed)
	SeedAdminEmail       string
	SeedAdminPassword    string
	SeedAdminOrgName     string
	SeedAdminDisplayName string

	// Platform admin seed (optional; email only — empty = no seed). The account
	// is created without a usable password; a one-time setup URL is logged at
	// startup and the operator picks the password through it. No credential
	// lives in the environment, so this is safe where SYNTROPY_SEED_ADMIN_* is
	// not (ApplyProductionPolicy leaves it alone).
	PlatformAdminEmail       string
	PlatformAdminOrgName     string
	PlatformAdminDisplayName string

	// Env is lab | staging | production (optional; public hosts also imply prod).
	Env string

	// Platform subscription (Syntropy's fee). Off unless SYNTROPY_PLATFORM_BILLING=1.
	// The Paystack secret is the platform account, never a tenant credential.
	PlatformBilling        bool
	PlatformPaystackSecret string
	PlatformPlanAmountKobo int64
	PlatformPastDueDays    int
	PlatformTrialDays      int

	// VoucherTakeover (SYNTROPY_VOUCHER_TAKEOVER=1) lets a voucher move to a
	// new phone and kicks the old session. Off unless set.
	VoucherTakeover bool

	// AccountingFreshAfter is the live-session window (default 150s).
	// AccountingStaleAfter is when open rows may be closed (default 240s).
	AccountingFreshAfter time.Duration
	AccountingStaleAfter time.Duration
}

// Load reads SYNTROPY_* environment variables.
func Load() (Config, error) {
	cfg := Config{
		CustomerTrustedProxyCIDRs: os.Getenv("SYNTROPY_CUSTOMER_TRUSTED_PROXY_CIDRS"),
		HTTPAddr:                  getenv("SYNTROPY_HTTP_ADDR", ":8080"),
		DatabaseURL:               os.Getenv("SYNTROPY_DATABASE_URL"),
		MigrateURL:                firstNonEmpty(os.Getenv("SYNTROPY_DATABASE_MIGRATE_URL"), os.Getenv("SYNTROPY_DATABASE_URL")),
		PublicAPIBase:             getenv("SYNTROPY_PUBLIC_API_BASE", "http://localhost"),
		PublicPortalBase:          getenv("SYNTROPY_PUBLIC_PORTAL_BASE", "http://localhost"),
		PublicAppBase:             getenv("SYNTROPY_PUBLIC_APP_BASE", "http://localhost"),
		LogLevel:                  getenv("SYNTROPY_LOG_LEVEL", "info"),
		KMSKeyID:                  getenv("SYNTROPY_KMS_KEY_ID", "local/dev"),
	}

	// Optional PORT override (some hosts inject it).
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		if !strings.HasPrefix(p, ":") {
			p = ":" + p
		}
		cfg.HTTPAddr = p
	}

	origins := getenv("SYNTROPY_CORS_ORIGINS", "http://localhost")
	for _, o := range strings.Split(origins, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, o)
		}
	}

	for _, o := range strings.Split(getenv("SYNTROPY_ADMIN_ORIGINS", "https://admin.syntropy.com.ng"), ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			return Config{}, fmt.Errorf("SYNTROPY_ADMIN_ORIGINS: %q must be scheme://host[:port]", o)
		}
		cfg.AdminOrigins = append(cfg.AdminOrigins, o)
	}
	cfg.TrustedProxyCIDRs = firstNonEmpty(os.Getenv("SYNTROPY_TRUSTED_PROXY_CIDRS"), cfg.CustomerTrustedProxyCIDRs)

	accessTTL, err := time.ParseDuration(getenv("SYNTROPY_JWT_ACCESS_TTL", "15m"))
	if err != nil {
		return Config{}, fmt.Errorf("SYNTROPY_JWT_ACCESS_TTL: %w", err)
	}
	refreshTTL, err := time.ParseDuration(getenv("SYNTROPY_JWT_REFRESH_TTL", "168h"))
	if err != nil {
		return Config{}, fmt.Errorf("SYNTROPY_JWT_REFRESH_TTL: %w", err)
	}
	cfg.JWTAccessTTL = accessTTL
	cfg.JWTRefreshTTL = refreshTTL
	cfg.JWTIssuer = getenv("SYNTROPY_JWT_ISSUER", "syntropy")
	cfg.JWTAudience = getenv("SYNTROPY_JWT_AUDIENCE", "syntropy-api")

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

	cfg.RadiusHost = getenv("SYNTROPY_RADIUS_HOST", "localhost")
	// MikroTik RADIUS client uses classic UDP 1812/1813 on the VPS public IP/DNS.
	cfg.RadiusAuthPort = getenvInt("SYNTROPY_RADIUS_AUTH_PORT", 1812)
	cfg.RadiusAcctPort = getenvInt("SYNTROPY_RADIUS_ACCT_PORT", 1813)
	// Non-standard ports only when SYNTROPY_RADIUS_USE_PROXY_PORT=1 (lab/edge cases).
	if cfg.RadiusAuthPort > 0 && cfg.RadiusAuthPort != 1812 && cfg.RadiusAuthPort != 1813 {
		if getenv("SYNTROPY_RADIUS_USE_PROXY_PORT", "0") != "1" {
			cfg.RadiusAuthPort = 1812
			if cfg.RadiusAcctPort == 0 || cfg.RadiusAcctPort > 65535 {
				cfg.RadiusAcctPort = 1813
			}
		}
	}
	cfg.WGHubEndpoint = getenv("SYNTROPY_WG_HUB_ENDPOINT", "localhost:51820")
	cfg.WGHubPublicKey = getenv("SYNTROPY_WG_HUB_PUBLIC_KEY", "")
	cfg.HubAgentBaseURL = os.Getenv("SYNTROPY_HUB_AGENT_BASE_URL")
	cfg.HubAgentToken = strings.TrimSpace(os.Getenv("SYNTROPY_HUB_AGENT_TOKEN"))
	cfg.RadiusSecret = strings.TrimSpace(os.Getenv("SYNTROPY_RADIUS_SECRET"))
	cfg.Env = strings.ToLower(strings.TrimSpace(getenv("SYNTROPY_ENV", "")))
	cfg.PaystackMock = getenv("SYNTROPY_PAYSTACK_MOCK", "0") == "1"
	cfg.CommsMock = getenv("SYNTROPY_COMMS_MOCK", "0") == "1"
	cfg.DocsPublic = getenv("SYNTROPY_DOCS_PUBLIC", "0") == "1"
	cfg.WorkerHealthAddr = getenv("SYNTROPY_WORKER_HEALTH_ADDR", "127.0.0.1:8081")
	if err := ProductionSecretsError(cfg.Env, cfg.PublicAPIBase, cfg.PublicPortalBase, accessSecret, refreshSecret, keyB64, cfg.HubAgentToken); err != nil {
		return Config{}, err
	}

	// Public host used when writing org_network_profiles after provision.
	cfg.PublicHost = firstNonEmpty(
		strings.TrimSpace(os.Getenv("SYNTROPY_PUBLIC_HOST")),
		hostOnlyFromURL(cfg.PublicAPIBase),
	)
	cfg.WGSubnet = getenv("SYNTROPY_WG_SUBNET", "10.0.0.0/24")
	cfg.WGHubAddress = strings.TrimSpace(os.Getenv("SYNTROPY_WG_HUB_ADDRESS"))
	cfg.SyslogEnable = getenv("SYNTROPY_SYSLOG_ENABLE", "0") == "1"
	// Local `go run` keeps fallback; production policy below forces strict.
	cfg.ProvisionStrict = getenv("SYNTROPY_PROVISION_STRICT", "0") == "1"
	cfg.BootstrapAllowEnvFallback = getenv("SYNTROPY_BOOTSTRAP_ALLOW_ENV_FALLBACK", "1") == "1"
	// Self-serve tenant creation (POST /v1/onboarding/organizations). Defaults to
	// the lab-only posture: open locally, closed on any public host. The value is
	// read, not forced, by ApplyProductionPolicy so an operator can open the door
	// deliberately (SYNTROPY_ALLOW_SIGNUP=1) without a code change.
	cfg.AllowSignup = getenvBool("SYNTROPY_ALLOW_SIGNUP", !ProductionLocked(cfg.Env, cfg.PublicAPIBase, cfg.PublicPortalBase))

	cfg.AllowRegistration = getenvBool("SYNTROPY_ALLOW_REGISTRATION", false)
	cfg.TurnstileSiteKey = strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY"))
	cfg.TurnstileSecret = strings.TrimSpace(os.Getenv("TURNSTILE_SECRET"))
	for _, h := range strings.Split(os.Getenv("TURNSTILE_HOSTNAMES"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			cfg.TurnstileHostnames = append(cfg.TurnstileHostnames, strings.ToLower(h))
		}
	}
	if (cfg.TurnstileSiteKey == "") != (cfg.TurnstileSecret == "") {
		return Config{}, fmt.Errorf("TURNSTILE_SITE_KEY and TURNSTILE_SECRET must be set together")
	}
	cfg.PrivacyURL = strings.TrimSpace(os.Getenv("SYNTROPY_PRIVACY_URL"))
	cfg.TermsURL = strings.TrimSpace(os.Getenv("SYNTROPY_TERMS_URL"))

	cfg.PlatformBilling = strings.TrimSpace(os.Getenv("SYNTROPY_PLATFORM_BILLING")) == "1"
	cfg.VoucherTakeover = strings.TrimSpace(os.Getenv("SYNTROPY_VOUCHER_TAKEOVER")) == "1"
	cfg.PlatformPaystackSecret = strings.TrimSpace(os.Getenv("SYNTROPY_PLATFORM_PAYSTACK_SECRET_KEY"))
	cfg.PlatformPlanAmountKobo = getenvKobo("SYNTROPY_PLATFORM_PLAN_AMOUNT_KOBO")
	cfg.PlatformPastDueDays = getenvInt("SYNTROPY_PLATFORM_PAST_DUE_DAYS", 7)
	cfg.PlatformTrialDays = getenvInt("SYNTROPY_PLATFORM_TRIAL_DAYS", 14)
	fresh, stale, err := ParseAccountingWindows(
		os.Getenv("SYNTROPY_ACCOUNTING_FRESH_AFTER"),
		os.Getenv("SYNTROPY_ACCOUNTING_STALE_AFTER"),
	)
	if err != nil {
		return Config{}, err
	}
	cfg.AccountingFreshAfter = fresh
	cfg.AccountingStaleAfter = stale

	cfg.SeedAdminEmail = strings.TrimSpace(os.Getenv("SYNTROPY_SEED_ADMIN_EMAIL"))
	cfg.SeedAdminPassword = os.Getenv("SYNTROPY_SEED_ADMIN_PASSWORD")
	cfg.SeedAdminOrgName = getenv("SYNTROPY_SEED_ADMIN_ORG", "Lab WISP")
	cfg.SeedAdminDisplayName = getenv("SYNTROPY_SEED_ADMIN_NAME", "Lab Admin")

	cfg.PlatformAdminEmail = strings.TrimSpace(strings.ToLower(os.Getenv("SYNTROPY_PLATFORM_ADMIN_EMAIL")))
	cfg.PlatformAdminOrgName = getenv("SYNTROPY_PLATFORM_ADMIN_ORG", "Platform")
	cfg.PlatformAdminDisplayName = getenv("SYNTROPY_PLATFORM_ADMIN_NAME", "Platform Admin")

	if err := ApplyProductionPolicy(&cfg); err != nil {
		return Config{}, err
	}
	if cfg.ProvisionStrict && len(cfg.RadiusSecret) < 16 {
		return Config{}, fmt.Errorf("SYNTROPY_RADIUS_SECRET must be at least 16 characters when SYNTROPY_PROVISION_STRICT=1")
	}

	return cfg, nil
}

// ApplyProductionPolicy disables lab-only levers on public / production hosts.
func ApplyProductionPolicy(cfg *Config) error {
	if cfg == nil || !ProductionLocked(cfg.Env, cfg.PublicAPIBase, cfg.PublicPortalBase) {
		return nil
	}
	cfg.ProvisionStrict = true
	cfg.BootstrapAllowEnvFallback = false
	if cfg.PaystackMock {
		return fmt.Errorf("SYNTROPY_PAYSTACK_MOCK=1 is forbidden in production")
	}
	if cfg.CommsMock {
		return fmt.Errorf("SYNTROPY_COMMS_MOCK=1 is forbidden in production")
	}
	if cfg.SeedAdminEmail != "" || strings.TrimSpace(cfg.SeedAdminPassword) != "" {
		return fmt.Errorf("SYNTROPY_SEED_ADMIN_* must be empty in production")
	}
	if IsPlaceholderSecret(cfg.RadiusSecret) {
		return fmt.Errorf("SYNTROPY_RADIUS_SECRET looks like a placeholder; generate a real secret")
	}
	for _, o := range cfg.AdminOrigins {
		if !strings.HasPrefix(o, "https://") {
			return fmt.Errorf("SYNTROPY_ADMIN_ORIGINS must be https in production (got %q)", o)
		}
	}
	return nil
}

func hostOnlyFromURL(u string) string {
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	if i := strings.IndexAny(u, "/:"); i >= 0 {
		return u[:i]
	}
	return u
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// getenvBool reads "1" as true; def applies only when the variable is unset.
func getenvBool(k string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	return v == "1"
}

// getenvKobo parses a kobo amount. Empty or non-positive means unset.
// Amounts are not capped at 65535 the way port-sized getenvInt values are.
func getenvKobo(k string) int64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

const (
	defaultAccountingFreshAfter = 150 * time.Second
	defaultAccountingStaleAfter = 240 * time.Second
	minAccountingWindow         = 30 * time.Second
	maxAccountingWindow         = time.Hour
)

// ParseAccountingWindows reads operator-configured live and stale accounting
// windows. Empty values keep the 150s/240s starting policy.
func ParseAccountingWindows(freshRaw, staleRaw string) (time.Duration, time.Duration, error) {
	fresh, err := parseAccountingDuration("SYNTROPY_ACCOUNTING_FRESH_AFTER", freshRaw, defaultAccountingFreshAfter)
	if err != nil {
		return 0, 0, err
	}
	stale, err := parseAccountingDuration("SYNTROPY_ACCOUNTING_STALE_AFTER", staleRaw, defaultAccountingStaleAfter)
	if err != nil {
		return 0, 0, err
	}
	if stale < fresh {
		return 0, 0, fmt.Errorf("SYNTROPY_ACCOUNTING_STALE_AFTER (%s) must be >= SYNTROPY_ACCOUNTING_FRESH_AFTER (%s)", stale, fresh)
	}
	return fresh, stale, nil
}

func parseAccountingDuration(name, raw string, def time.Duration) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if d < minAccountingWindow || d > maxAccountingWindow {
		return 0, fmt.Errorf("%s must be between %s and %s", name, minAccountingWindow, maxAccountingWindow)
	}
	return d, nil
}

func getenvInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 || n > 65535 {
		return def
	}
	return n
}

// MockForbidden is true when payment HMAC/verify must not be skipped.
func MockForbidden(mock bool, env, publicAPI, publicPortal string) bool {
	if !mock {
		return false
	}
	return ProductionLocked(env, publicAPI, publicPortal)
}

// ProductionLocked is true for explicit production or any public (non-lab) host.
func ProductionLocked(env, publicAPI, publicPortal string) bool {
	e := strings.ToLower(strings.TrimSpace(env))
	if e == "production" || e == "prod" {
		return true
	}
	return !isLabHost(publicAPI) || !isLabHost(publicPortal)
}

// Known committed / example secrets that must never ship as production values.
const (
	committedKMSZero    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	committedKMSCompose = "5DHEjDU6SWkZgr/0kfRuxzBTKgfdrPASZKy9dZ0pdFQ="
	defaultLabHubToken  = "lab-hub-token-change-me"
)

// IsPlaceholderSecret reports well-known example, lab, or committed secrets.
func IsPlaceholderSecret(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" {
		return false
	}
	if s == strings.ToLower(committedKMSZero) || s == strings.ToLower(committedKMSCompose) {
		return true
	}
	if s == defaultLabHubToken || strings.Contains(s, "lab-hub-token") {
		return true
	}
	return strings.Contains(s, "change-me") ||
		strings.Contains(s, "change_me") ||
		strings.Contains(s, "changeme")
}

// ProductionSecretsError rejects placeholder JWT/KMS/hub values on public hosts.
func ProductionSecretsError(env, publicAPI, publicPortal, jwtAccess, jwtRefresh, kmsB64, hubToken string) error {
	if !ProductionLocked(env, publicAPI, publicPortal) {
		return nil
	}
	switch {
	case IsPlaceholderSecret(jwtAccess):
		return fmt.Errorf("SYNTROPY_JWT_ACCESS_SECRET looks like a placeholder; generate a real secret")
	case IsPlaceholderSecret(jwtRefresh):
		return fmt.Errorf("SYNTROPY_JWT_REFRESH_SECRET looks like a placeholder; generate a real secret")
	case IsPlaceholderSecret(kmsB64):
		return fmt.Errorf("SYNTROPY_KMS_MASTER_KEY_B64 is a committed example key; generate a new 32-byte key")
	case strings.TrimSpace(hubToken) == "":
		return fmt.Errorf("SYNTROPY_HUB_AGENT_TOKEN is required in production")
	case IsPlaceholderSecret(hubToken):
		return fmt.Errorf("SYNTROPY_HUB_AGENT_TOKEN looks like a placeholder; generate a real token")
	}
	return nil
}

func isLabHost(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	if u == "" {
		return true
	}
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	host := u
	if i := strings.IndexAny(u, "/:"); i >= 0 {
		host = u[:i]
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "0.0.0.0" {
		return true
	}
	// RFC 6761: names under .localhost are loopback, so a two-host local
	// stack (app.localhost, admin.localhost) must not trip production lock.
	if strings.HasSuffix(host, ".localhost") {
		return true
	}
	// RFC1918 loopback-style benches count as lab too: a private LAN address
	// is not a public production edge (bench 2026-10-04: the Mac's cable IP
	// 192.168.88.50 must not trip the production lockdown).
	if ip := net.ParseIP(host); ip != nil && ip.IsPrivate() {
		return true
	}
	return false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ApplyWorkerDatabaseURL points a worker process at SYNTROPY_WORKER_DATABASE_URL
// when that value is set. The API must not call this. OpenShip injects one
// project env into every service and does not expand ${VAR}, so this URL is a
// separate full connection string. An empty value keeps SYNTROPY_DATABASE_URL,
// which local compose overrides on the worker service only.
func ApplyWorkerDatabaseURL(cfg Config, workerURL string) Config {
	if u := strings.TrimSpace(workerURL); u != "" {
		cfg.DatabaseURL = u
	}
	return cfg
}

// RejectWorkerDatabaseURL refuses an API process whose database user is the
// BYPASSRLS worker. Load does not call this: the worker process uses Load too.
func RejectWorkerDatabaseURL(databaseURL string) error {
	if strings.EqualFold(databaseUser(databaseURL), "syntropy_worker") {
		return fmt.Errorf("API database user must not be syntropy_worker")
	}
	return nil
}

func databaseUser(dsn string) string {
	if strings.Contains(dsn, "://") {
		u, err := url.Parse(dsn)
		if err == nil {
			if u.User != nil && u.User.Username() != "" {
				return u.User.Username()
			}
			if q := u.Query().Get("user"); q != "" {
				return q
			}
		}
	}
	for _, part := range strings.Fields(dsn) {
		if strings.HasPrefix(strings.ToLower(part), "user=") {
			return part[len("user="):]
		}
	}
	return ""
}
