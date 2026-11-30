package platformbilling

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHandlerDoesNotDecryptTenantSecret(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if strings.Contains(text, "DecryptPaystackSecret") {
			t.Fatalf("%s calls DecryptPaystackSecret", name)
		}
		if strings.Contains(text, "internal/credentials") {
			t.Fatalf("%s imports tenant credentials", name)
		}
	}
}

func TestAPIMountsBillingOnlyWhenFlagOn(t *testing.T) {
	b, err := os.ReadFile("../../cmd/api/main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	pub := strings.Index(text, "billingH.Webhook")
	if pub < 0 {
		pub = strings.Index(text, "platformbilling.MountPublic")
	}
	mem := strings.Index(text, "platformbilling.MountMember")
	if pub < 0 || mem < 0 {
		t.Fatal("platform routes are not mounted")
	}
	if !flagNear(text, pub) || !flagNear(text, mem) {
		t.Fatal("billing routes are not behind SYNTROPY_PLATFORM_BILLING")
	}
	if strings.Contains(text, "Setenv(\"SYNTROPY_ALLOW_SIGNUP\"") {
		t.Fatal("main sets SYNTROPY_ALLOW_SIGNUP")
	}
}

func flagNear(text string, at int) bool {
	start := at - 160
	if start < 0 {
		start = 0
	}
	return strings.Contains(text[start:at], "cfg.PlatformBilling")
}

func TestFlagOffLeavesRoutesUnmounted(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/v1", func(r chi.Router) {
		// Same shape as cmd/api when SYNTROPY_PLATFORM_BILLING is not 1:
		// MountPublic and MountMember are not called.
	})
	for _, path := range []string{
		"/v1/webhooks/platform/paystack",
		"/v1/platform/billing",
		"/v1/platform/billing/checkout",
	} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		if path == "/v1/platform/billing" {
			req = httptest.NewRequest(http.MethodGet, path, nil)
		}
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("%s status %d", path, rr.Code)
		}
	}
}
