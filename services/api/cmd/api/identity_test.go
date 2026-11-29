package main

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
)

func TestBuildIdentityRefusesANonAuthulaProvider(t *testing.T) {
	t.Setenv("AUTHULA_DATABASE_URL", "")
	t.Setenv("AUTHULA_SECRET", "")
	t.Setenv("AUTHULA_SECRETS", "")
	t.Setenv("AUTHULA_BASE_URL", "")
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour).WithIssuerAudience("syntropy", "syntropy-api")
	svc := auth.NewService(nil, tokens)
	for _, provider := range []string{"local", "", "other"} {
		cfg := config.Config{
			IdentityProvider:   provider,
			DatabaseURL:        "postgres://syntropy:secret-app@127.0.0.1:5433/syntropy",
			AuthulaDatabaseURL: "postgres://authula:secret-auth@127.0.0.1:5433/syntropy?options=-csearch_path%3Dauthula",
			JWTIssuer:          "syntropy",
			JWTAudience:        "syntropy-api",
			AuthulaIssuer:      "http://127.0.0.1:8080/authula",
			PublicAPIBase:      "http://127.0.0.1:8080",
		}
		got := mustFailIdentity(t, cfg, svc, tokens)
		if !strings.Contains(got, "must be authula") {
			t.Fatalf("provider %q: %s", provider, got)
		}
	}
}

func TestBuildIdentityAuthulaRefusesAnUnsafeStart(t *testing.T) {
	t.Setenv("AUTHULA_DATABASE_URL", "")
	t.Setenv("AUTHULA_SECRET", "")
	t.Setenv("AUTHULA_SECRETS", "")
	t.Setenv("AUTHULA_BASE_URL", "")
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour).WithIssuerAudience("syntropy", "syntropy-api")
	svc := auth.NewService(nil, tokens)
	base := config.Config{
		IdentityProvider:   "authula",
		DatabaseURL:        "postgres://app:secret-app@127.0.0.1:54331/phase_e_app_test?sslmode=disable",
		AuthulaDatabaseURL: "postgres://authula:secret-auth@127.0.0.1:54331/phase_e_auth_proof?sslmode=disable&options=-csearch_path%3Dauthula",
		JWTIssuer:          "syntropy",
		JWTAudience:        "syntropy-api",
		AuthulaIssuer:      "http://127.0.0.1:8080/authula",
		AuthulaAudience:    "authula",
		AuthulaSecret:      base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")),
		AuthulaBasePath:    "/authula",
		PublicAPIBase:      "http://127.0.0.1:8080",
		JWTAccessTTL:       15 * time.Minute,
		JWTRefreshTTL:      168 * time.Hour,
	}
	empty := base
	empty.AuthulaDatabaseURL = ""
	if _, _, _, err := buildIdentity(context.Background(), empty, nil, svc, tokens); err == nil || strings.Contains(err.Error(), "secret-auth") {
		t.Fatal(scrubIdentityErr(err))
	}
	same := base
	same.AuthulaIssuer = "syntropy"
	err := mustFailIdentity(t, same, svc, tokens)
	if !strings.Contains(err, "must differ") {
		t.Fatal(err)
	}
	unknown := base
	unknown.IdentityProvider = "other"
	if got := mustFailIdentity(t, unknown, svc, tokens); !strings.Contains(got, "must be authula") {
		t.Fatal(got)
	}
	local := base
	local.IdentityProvider = "local"
	if got := mustFailIdentity(t, local, svc, tokens); !strings.Contains(got, "must be authula") {
		t.Fatal(got)
	}
}

func mustFailIdentity(t *testing.T, cfg config.Config, svc *auth.Service, tokens *auth.TokenService) string {
	t.Helper()
	_, _, _, err := buildIdentity(context.Background(), cfg, nil, svc, tokens)
	if err == nil {
		t.Fatal("expected startup to fail")
	}
	msg := scrubIdentityErr(err)
	if strings.Contains(msg, "secret-auth") || strings.Contains(msg, "postgres://") {
		t.Fatal("startup error contained a url or a password")
	}
	return msg
}

func scrubIdentityErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

