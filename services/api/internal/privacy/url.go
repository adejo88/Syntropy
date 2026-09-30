package privacy

import (
	"fmt"
	"net/url"
	"strings"
)

// SanitizePublicURL allows only http(s) http(s) URLs for branding / logo.
// javascript:, data:, and file: are rejected.
func SanitizePublicURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 2048 {
		return "", fmt.Errorf("url too long")
	}
	if !strings.Contains(s, "://") && !strings.HasPrefix(s, "javascript:") && !strings.HasPrefix(s, "data:") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid url")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		// ok
	case "http":
		host := strings.ToLower(u.Hostname())
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return "", fmt.Errorf("http urls are only allowed for localhost")
		}
	default:
		return "", fmt.Errorf("url must be https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("url host required")
	}
	return u.String(), nil
}
