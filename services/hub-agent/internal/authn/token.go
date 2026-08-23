package authn

import (
	"crypto/subtle"
	"strings"
)

const DefaultLabToken = "lab-hub-token-change-me"

// TokenForbidden is true when the process must not start with this token.
// Lab (INSECURE_LAB=1) may use an empty or example token; production may not.
func TokenForbidden(token string, insecureLab bool) bool {
	if insecureLab {
		return false
	}
	t := strings.TrimSpace(token)
	if t == "" {
		return true
	}
	return IsPlaceholderToken(t)
}

// IsPlaceholderToken reports well-known example / committed tokens.
func IsPlaceholderToken(token string) bool {
	s := strings.ToLower(strings.TrimSpace(token))
	if s == "" {
		return false
	}
	if s == DefaultLabToken || strings.Contains(s, "lab-hub-token") {
		return true
	}
	return strings.Contains(s, "change-me") ||
		strings.Contains(s, "change_me") ||
		strings.Contains(s, "changeme")
}

// InsecureLabForbidden is true when INSECURE_LAB=1 is set outside SYNTROPY_ENV=lab.
func InsecureLabForbidden(insecureLab bool, env string) bool {
	if !insecureLab {
		return false
	}
	return strings.ToLower(strings.TrimSpace(env)) != "lab"
}

// TokenMatch is a constant-time compare. Empty want never matches.
func TokenMatch(got, want string) bool {
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
