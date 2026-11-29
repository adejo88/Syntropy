package config

import "testing"

func TestMockForbidden(t *testing.T) {
	cases := []struct {
		name    string
		mock    bool
		env     string
		api     string
		portal  string
		wantBan bool
	}{
		{name: "lab mock localhost", mock: true, env: "", api: "http://localhost", portal: "http://localhost"},
		{name: "lab mock 127", mock: true, env: "lab", api: "http://127.0.0.1:8080", portal: "http://127.0.0.1"},
		{name: "mock off public ok", mock: false, env: "production", api: "https://syntropy.com.ng", portal: "https://syntropy.com.ng"},
		{name: "explicit production", mock: true, env: "production", api: "http://localhost", wantBan: true},
		{name: "public https host", mock: true, env: "", api: "https://syntropy.com.ng", portal: "http://localhost", wantBan: true},
		{name: "public portal", mock: true, env: "", api: "http://localhost", portal: "https://gate.syntropy.io", wantBan: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MockForbidden(tc.mock, tc.env, tc.api, tc.portal)
			if got != tc.wantBan {
				t.Fatalf("got %v want %v", got, tc.wantBan)
			}
		})
	}
}

func TestIsLabHost(t *testing.T) {
	if !isLabHost("http://localhost") || !isLabHost("http://127.0.0.1:8080") {
		t.Fatal("lab hosts")
	}
	if !isLabHost("http://app.localhost") || !isLabHost("http://admin.localhost") {
		t.Fatal(".localhost is a loopback name (RFC 6761)")
	}
	if isLabHost("https://syntropy.com.ng") || isLabHost("https://app.example.com") {
		t.Fatal("public hosts must not be lab")
	}
}

func TestProductionLockedLocalhostSubdomains(t *testing.T) {
	if ProductionLocked("development", "http://app.localhost", "http://app.localhost") {
		t.Fatal("app.localhost must not be production-locked")
	}
	if MockForbidden(true, "development", "http://app.localhost", "http://app.localhost") {
		t.Fatal("paystack mock must be allowed on app.localhost")
	}
}

func TestIsPlaceholderSecret(t *testing.T) {
	placeholders := []string{
		"lab-hub-token-change-me",
		"dev-access-secret-change-me-min-32-chars!!",
		"CHANGE_ME_STRONG",
		"change-me-hub-agent-token",
		committedKMSZero,
		committedKMSCompose,
		committedAuthulaDev,
	}
	for _, p := range placeholders {
		if !IsPlaceholderSecret(p) {
			t.Fatalf("expected placeholder: %s", p)
		}
	}
	if IsPlaceholderSecret("") {
		t.Fatal("empty is handled separately")
	}
	if IsPlaceholderSecret("xK9fQ2mN8pL4vR7wT1yU6iO3aS5dF0gH") {
		t.Fatal("random secret must not be a placeholder")
	}
}

func TestProductionSecretsError(t *testing.T) {
	realJWT := "this-is-a-real-jwt-secret-32chars!!"
	realKMS := "not-the-committed-example-key-value="
	realHub := "a-long-random-hub-token-not-an-example"

	if err := ProductionSecretsError("production", "https://syntropy.com.ng", "https://syntropy.com.ng",
		"dev-access-secret-change-me-min-32-chars!!", realJWT, realKMS, realHub); err == nil {
		t.Fatal("expected jwt placeholder error")
	}
	if err := ProductionSecretsError("production", "https://syntropy.com.ng", "https://syntropy.com.ng",
		realJWT, realJWT, committedKMSCompose, realHub); err == nil {
		t.Fatal("expected committed kms error")
	}
	if err := ProductionSecretsError("production", "https://syntropy.com.ng", "https://syntropy.com.ng",
		realJWT, realJWT, realKMS, ""); err == nil {
		t.Fatal("expected empty hub token error")
	}
	if err := ProductionSecretsError("production", "https://syntropy.com.ng", "https://syntropy.com.ng",
		realJWT, realJWT, realKMS, "lab-hub-token-change-me"); err == nil {
		t.Fatal("expected lab hub token error")
	}
	if err := ProductionSecretsError("production", "https://syntropy.com.ng", "https://syntropy.com.ng",
		realJWT, realJWT, realKMS, realHub); err != nil {
		t.Fatalf("real secrets must be allowed: %v", err)
	}
	if err := ProductionSecretsError("", "http://localhost", "http://localhost",
		"dev-access-secret-change-me-min-32-chars!!", realJWT, committedKMSCompose, "lab-hub-token-change-me"); err != nil {
		t.Fatalf("lab must allow placeholders: %v", err)
	}
	if !ProductionLocked("production", "http://localhost", "http://localhost") {
		t.Fatal("explicit production is locked")
	}
}

func TestApplyProductionPolicyForbidsLabLevers(t *testing.T) {
	base := Config{
		Env:              "production",
		PublicAPIBase:    "https://syntropy.com.ng",
		PublicPortalBase: "https://syntropy.com.ng",
		RadiusSecret:     "a-real-radius-secret-32",
	}
	if err := ApplyProductionPolicy(&base); err != nil {
		t.Fatalf("clean production config: %v", err)
	}
	if !base.ProvisionStrict || base.BootstrapAllowEnvFallback {
		t.Fatal("production must force strict provision and disable env fallback")
	}

	mockPay := base
	mockPay.PaystackMock = true
	if err := ApplyProductionPolicy(&mockPay); err == nil {
		t.Fatal("paystack mock")
	}
	mockComms := base
	mockComms.CommsMock = true
	if err := ApplyProductionPolicy(&mockComms); err == nil {
		t.Fatal("comms mock")
	}
	seed := base
	seed.SeedAdminEmail = "admin@lab.syntropy.io"
	if err := ApplyProductionPolicy(&seed); err == nil {
		t.Fatal("seed admin")
	}
	ph := base
	ph.RadiusSecret = "change-me-radius-secret-16"
	if err := ApplyProductionPolicy(&ph); err == nil {
		t.Fatal("placeholder radius secret")
	}
}

func TestApplyProductionPolicyAllowsLab(t *testing.T) {
	cfg := Config{
		Env:                       "",
		PublicAPIBase:             "http://localhost",
		PublicPortalBase:          "http://localhost",
		PaystackMock:              true,
		CommsMock:                 true,
		SeedAdminEmail:            "admin@lab.syntropy.io",
		BootstrapAllowEnvFallback: true,
	}
	if err := ApplyProductionPolicy(&cfg); err != nil {
		t.Fatalf("lab must keep mock/seed/fallback: %v", err)
	}
	if cfg.ProvisionStrict {
		t.Fatal("lab must not force provision strict")
	}
}

// A1: self-serve signup defaults to the lab posture — open on a lab host, closed
// on any public host — and stays explicitly overridable in either direction, so
// opening the door is an env decision rather than a code change.
func TestAllowSignupDefaultFollowsProductionLock(t *testing.T) {
	load := func(overrides map[string]string) Config {
		t.Setenv("SYNTROPY_DATABASE_URL", "postgres://syn@127.0.0.1:5433/syntropy")
		t.Setenv("SYNTROPY_JWT_ACCESS_SECRET", "this-is-a-real-jwt-secret-32chars!!")
		t.Setenv("SYNTROPY_JWT_REFRESH_SECRET", "this-is-also-a-real-secret-32chars!!")
		t.Setenv("SYNTROPY_KMS_MASTER_KEY_B64", "dGVzdC1rZXktdGVzdC1rZXktdGVzdC1rZXktMzJieXQ=")
		t.Setenv("SYNTROPY_RADIUS_SECRET", "a-real-radius-secret-32")
		t.Setenv("SYNTROPY_HUB_AGENT_TOKEN", "a-long-random-hub-token-not-an-example")
		t.Setenv("SYNTROPY_ENV", "")
		t.Setenv("SYNTROPY_ALLOW_SIGNUP", "")
		t.Setenv("SYNTROPY_PAYSTACK_MOCK", "0")
		t.Setenv("SYNTROPY_COMMS_MOCK", "0")
		t.Setenv("SYNTROPY_SEED_ADMIN_EMAIL", "")
		t.Setenv("SYNTROPY_SEED_ADMIN_PASSWORD", "")
		t.Setenv("SYNTROPY_PUBLIC_API_BASE", "http://localhost")
		t.Setenv("SYNTROPY_PUBLIC_PORTAL_BASE", "http://localhost")
		for k, v := range overrides {
			t.Setenv(k, v)
		}
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		return cfg
	}
	public := map[string]string{
		"SYNTROPY_PUBLIC_API_BASE":    "https://api.syntropy.com.ng",
		"SYNTROPY_PUBLIC_PORTAL_BASE": "https://gate.syntropy.com.ng",
	}

	if !load(nil).AllowSignup {
		t.Error("lab host must keep self-serve signup available")
	}
	if load(map[string]string{"SYNTROPY_ALLOW_SIGNUP": "0"}).AllowSignup {
		t.Error("SYNTROPY_ALLOW_SIGNUP=0 must close signup in the lab")
	}
	if load(public).AllowSignup {
		t.Error("public host must default to signup closed")
	}
	lock := map[string]string{"SYNTROPY_ALLOW_SIGNUP": "1"}
	for k, v := range public {
		lock[k] = v
	}
	if !load(lock).AllowSignup {
		t.Error("SYNTROPY_ALLOW_SIGNUP=1 must open signup even on a public host")
	}
}

func TestApplyWorkerDatabaseURL(t *testing.T) {
	base := Config{DatabaseURL: "postgres://syntropy_app:pw@127.0.0.1:5433/syntropy"}
	kept := ApplyWorkerDatabaseURL(base, "  ")
	if kept.DatabaseURL != base.DatabaseURL {
		t.Fatalf("empty worker URL changed the API URL: %s", kept.DatabaseURL)
	}
	worker := ApplyWorkerDatabaseURL(base, " postgres://syntropy_worker:pw@127.0.0.1:5433/syntropy ")
	if worker.DatabaseURL != "postgres://syntropy_worker:pw@127.0.0.1:5433/syntropy" {
		t.Fatalf("worker URL: %s", worker.DatabaseURL)
	}
	if base.DatabaseURL != "postgres://syntropy_app:pw@127.0.0.1:5433/syntropy" {
		t.Fatal("apply mutated the API config")
	}
}

func TestRejectWorkerDatabaseURL(t *testing.T) {
	if err := RejectWorkerDatabaseURL("postgres://syntropy_app:pw@127.0.0.1:5433/syntropy_test?sslmode=disable"); err != nil {
		t.Fatal(err)
	}
	if err := RejectWorkerDatabaseURL("host=127.0.0.1 user=syntropy_app dbname=syntropy_test"); err != nil {
		t.Fatal(err)
	}
	for _, dsn := range []string{
		"postgres://syntropy_worker:pw@127.0.0.1:5433/syntropy_test",
		"postgres://db.internal/syntropy_test?user=Syntropy_Worker",
		"host=127.0.0.1 user=syntropy_worker dbname=syntropy_test",
	} {
		if err := RejectWorkerDatabaseURL(dsn); err == nil {
			t.Fatal("expected syntropy_worker to be refused")
		}
	}
}

func TestAdminOriginsParsedAndHTTPSInProduction(t *testing.T) {
	t.Setenv("SYNTROPY_JWT_ACCESS_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("SYNTROPY_JWT_REFRESH_SECRET", "abcdef0123456789abcdef0123456789")
	t.Setenv("SYNTROPY_KMS_MASTER_KEY_B64", "5DHEjDU6SWkZgr/0kfRuxzBTKgfdrPASZKy9dZ0pdFQ=")
	t.Setenv("SYNTROPY_DATABASE_URL", "postgres://x@localhost/x")
	t.Setenv("SYNTROPY_ADMIN_ORIGINS", "http://admin.localhost:3000/, https://admin.example.test")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AdminOrigins) != 2 || cfg.AdminOrigins[0] != "http://admin.localhost:3000" {
		t.Fatalf("origins %v", cfg.AdminOrigins)
	}
	cfg.Env = "production"
	cfg.RadiusSecret = "a-real-looking-radius-secret-9f2c1"
	if err := ApplyProductionPolicy(&cfg); err == nil {
		t.Fatal("http admin origin accepted in production")
	}
	t.Setenv("SYNTROPY_ADMIN_ORIGINS", "https://admin.example.test/path")
	if _, err := Load(); err == nil {
		t.Fatal("origin with a path accepted")
	}
}

func TestIdentityConfigDefaultsToAuthula(t *testing.T) {
	t.Setenv("SYNTROPY_JWT_ACCESS_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("SYNTROPY_JWT_REFRESH_SECRET", "abcdef0123456789abcdef0123456789")
	t.Setenv("SYNTROPY_KMS_MASTER_KEY_B64", "5DHEjDU6SWkZgr/0kfRuxzBTKgfdrPASZKy9dZ0pdFQ=")
	t.Setenv("SYNTROPY_DATABASE_URL", "postgres://x@localhost/x")
	t.Setenv("SYNTROPY_ENV", "")
	t.Setenv("SYNTROPY_PUBLIC_API_BASE", "http://localhost")
	t.Setenv("SYNTROPY_PUBLIC_PORTAL_BASE", "http://localhost")
	t.Setenv("SYNTROPY_ADMIN_ORIGINS", "https://admin.syntropy.com.ng")
	t.Setenv("SYNTROPY_PAYSTACK_MOCK", "0")
	t.Setenv("SYNTROPY_COMMS_MOCK", "0")
	t.Setenv("SYNTROPY_SEED_ADMIN_EMAIL", "")
	t.Setenv("SYNTROPY_SEED_ADMIN_PASSWORD", "")
	t.Setenv("SYNTROPY_IDENTITY_PROVIDER", "")
	t.Setenv("SYNTROPY_AUTHULA_DATABASE_URL", "")
	t.Setenv("SYNTROPY_AUTHULA_BASE_PATH", "")
	t.Setenv("SYNTROPY_AUTHULA_ISSUER", "")
	t.Setenv("SYNTROPY_AUTHULA_AUDIENCE", "")
	t.Setenv("SYNTROPY_AUTHULA_SECRET", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IdentityProvider != "authula" || cfg.AuthulaDatabaseURL != "" || cfg.AuthulaBasePath != "/authula" {
		t.Fatalf("provider %q url %q path %q", cfg.IdentityProvider, cfg.AuthulaDatabaseURL, cfg.AuthulaBasePath)
	}
	if cfg.AuthulaIssuer != "" || cfg.AuthulaAudience != "" || cfg.AuthulaSecret != "" {
		t.Fatal("authula defaults were not empty")
	}

	t.Setenv("SYNTROPY_IDENTITY_PROVIDER", "authula")
	t.Setenv("SYNTROPY_AUTHULA_DATABASE_URL", " postgres://authula@127.0.0.1:54329/phase_d_proof ")
	t.Setenv("SYNTROPY_AUTHULA_BASE_PATH", "/authula")
	t.Setenv("SYNTROPY_AUTHULA_ISSUER", "http://127.0.0.1:8080/authula")
	t.Setenv("SYNTROPY_AUTHULA_AUDIENCE", "authula")
	t.Setenv("SYNTROPY_AUTHULA_SECRET", "5DHEjDU6SWkZgr/0kfRuxzBTKgfdrPASZKy9dZ0pdFQ=")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IdentityProvider != "authula" || cfg.AuthulaDatabaseURL != "postgres://authula@127.0.0.1:54329/phase_d_proof" {
		t.Fatal("authula provider or database url was not loaded")
	}
	if cfg.AuthulaBasePath != "/authula" || cfg.AuthulaIssuer != "http://127.0.0.1:8080/authula" || cfg.AuthulaAudience != "authula" {
		t.Fatal("authula issuer or audience was not loaded")
	}
	if cfg.AuthulaSecret != "5DHEjDU6SWkZgr/0kfRuxzBTKgfdrPASZKy9dZ0pdFQ=" {
		t.Fatal("authula secret was not loaded")
	}
}
