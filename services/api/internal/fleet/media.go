package fleet

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

const (
	maxLogoBytes   = 512 * 1024
	maxBannerBytes = 2 * 1024 * 1024
)

var allowedMediaTypes = map[string]struct{}{
	"image/png":  {},
	"image/jpeg": {},
	"image/webp": {},
}

// ValidateMedia checks kind, MIME, and size before storing site media.
func ValidateMedia(kind, contentType string, size int) error {
	switch kind {
	case "logo", "banner", "background":
	default:
		return fmt.Errorf("%w: kind must be logo, banner, or background", ErrInvalidInput)
	}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if _, ok := allowedMediaTypes[ct]; !ok {
		return fmt.Errorf("%w: use PNG, JPEG, or WebP (not SVG)", ErrInvalidInput)
	}
	limit := maxBannerBytes
	if kind == "logo" {
		limit = maxLogoBytes
	}
	if size <= 0 || size > limit {
		return fmt.Errorf("%w: file too large or empty", ErrInvalidInput)
	}
	return nil
}

// PublicMediaPath is the unauthenticated URL stored in branding JSON.
func PublicMediaPath(siteID uuid.UUID, kind string) string {
	return "/v1/public/sites/" + siteID.String() + "/media/" + kind
}

// IsPublicMediaURL reports whether s is a same-origin site media path (no traversal).
func IsPublicMediaURL(s string) bool {
	s = strings.TrimSpace(s)
	prefix := "/v1/public/sites/"
	if !strings.HasPrefix(s, prefix) {
		return false
	}
	rest := strings.TrimPrefix(s, prefix)
	if strings.Contains(rest, "..") || strings.Contains(rest, "//") {
		return false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "media" {
		return false
	}
	if _, err := uuid.Parse(parts[0]); err != nil {
		return false
	}
	switch parts[2] {
	case "logo", "banner", "background":
		return true
	default:
		return false
	}
}

func brandingURLKeyForKind(kind string) string {
	switch kind {
	case "logo":
		return "logo_url"
	case "banner":
		return "banner_url"
	case "background":
		return "background_url"
	default:
		return ""
	}
}
