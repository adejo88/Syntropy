package authula

import (
	"regexp"
	"strings"
)

var postgresURL = regexp.MustCompile(`postgres(?:ql)?://[^\s'"]+`)

// scrub removes database URLs from a string before it is logged or returned.
func scrub(s string) string {
	return postgresURL.ReplaceAllString(s, "postgres://redacted")
}

func scrubSecret(s, secret string) string {
	s = scrub(s)
	if secret != "" {
		s = strings.ReplaceAll(s, secret, "redacted")
	}
	return s
}
