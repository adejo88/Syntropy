package fleet

import (
	"testing"

	"github.com/google/uuid"
)

func TestValidateMediaAcceptsPNGLogo(t *testing.T) {
	if err := ValidateMedia("logo", "image/png", 120_000); err != nil {
		t.Fatal(err)
	}
}

func TestValidateMediaRejectsSVG(t *testing.T) {
	if err := ValidateMedia("logo", "image/svg+xml", 1000); err == nil {
		t.Fatal("svg must be rejected")
	}
}

func TestValidateMediaRejectsOversizedLogo(t *testing.T) {
	if err := ValidateMedia("logo", "image/jpeg", 600*1024); err == nil {
		t.Fatal("logo over 512KiB must be rejected")
	}
}

func TestValidateMediaRejectsUnknownKind(t *testing.T) {
	if err := ValidateMedia("favicon", "image/png", 100); err == nil {
		t.Fatal("unknown kind")
	}
}

func TestPublicMediaPath(t *testing.T) {
	id := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	got := PublicMediaPath(id, "logo")
	want := "/v1/public/sites/550e8400-e29b-41d4-a716-446655440000/media/logo"
	if got != want {
		t.Fatalf("got %s", got)
	}
	if !IsPublicMediaURL(got) {
		t.Fatal("path should be accepted as branding URL")
	}
	if IsPublicMediaURL("https://evil.example/x") {
		t.Fatal("https CDN is not a public media path")
	}
	if IsPublicMediaURL("/v1/public/sites/../media/logo") {
		t.Fatal("path traversal")
	}
}
