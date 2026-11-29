package identity

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOpenAPIRecordsProviderUnavailable(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..")
	repo := filepath.Join(root, "..", "..")
	for _, path := range []string{
		filepath.Join(root, "openapi", "openapi-v1.yaml"),
		filepath.Join(repo, "docs", "api", "openapi-v1.yaml"),
	} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if strings.Count(text, "AuthProviderUnavailable") < 3 {
			t.Fatalf("%s is missing the provider-unavailable response", path)
		}
		if strings.Count(text, "AUTH_PROVIDER_UNAVAILABLE") != 1 || !strings.Contains(text, "authentication provider unavailable") {
			t.Fatalf("%s response body drifted", path)
		}
		logout := strings.Index(text, "operationId: authLogout")
		next := strings.Index(text[logout:], "\n  /v1/")
		if logout < 0 || next < 0 || strings.Contains(text[logout:logout+next], "AuthProviderUnavailable") {
			t.Fatal("logout gained a provider-unavailable response")
		}
	}
}
