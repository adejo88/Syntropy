package auth

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// RefreshCookieName is the platform-host refresh credential. The browser
	// reaches the API through the Next.js /v1 proxy on the admin host, so the
	// cookie is host-only on that host and the tenant host never receives it.
	RefreshCookieName = "syntropy_refresh"
	// RefreshCookiePath covers login, refresh, and logout.
	RefreshCookiePath = "/v1/auth"
	// DefaultAdminOrigin is the production platform host. plat is minted only
	// for requests whose Origin is one of the configured admin origins.
	DefaultAdminOrigin = "https://admin.syntropy.com.ng"
	// ClientHeader is required when the cookie is the only refresh credential.
	// A cross-site form cannot set it.
	ClientHeader = "X-Syntropy-Client"
)

var (
	adminOriginsMu sync.RWMutex
	adminOrigins   = []string{DefaultAdminOrigin}
)

// SetAdminOrigins replaces the admin origin list (SYNTROPY_ADMIN_ORIGINS).
// Entries are exact scheme://host[:port] strings. An empty list keeps the
// production default so a missing variable never opens plat to every origin.
func SetAdminOrigins(origins []string) {
	out := make([]string, 0, len(origins))
	for _, o := range origins {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" {
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		out = []string{DefaultAdminOrigin}
	}
	adminOriginsMu.Lock()
	adminOrigins = out
	adminOriginsMu.Unlock()
}

// AdminOrigins returns a copy of the configured admin origins.
func AdminOrigins() []string {
	adminOriginsMu.RLock()
	defer adminOriginsMu.RUnlock()
	return append([]string(nil), adminOrigins...)
}

// PrimaryAdminOrigin is the first configured admin origin (setup links).
func PrimaryAdminOrigin() string {
	adminOriginsMu.RLock()
	defer adminOriginsMu.RUnlock()
	return adminOrigins[0]
}

// IsAdminOrigin reports whether origin exactly matches a configured admin origin.
func IsAdminOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	adminOriginsMu.RLock()
	defer adminOriginsMu.RUnlock()
	for _, o := range adminOrigins {
		if origin == o {
			return true
		}
	}
	return false
}

// AdminOriginRequest reports whether this request comes from the platform host
// (its browser Origin is a configured admin origin), or carries
// X-Syntropy-Client: admin with no Origin (a non-browser client). A page on the
// tenant host cannot forge Origin, so a tenant-host XSS never gets plat.
func AdminOriginRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if IsAdminOrigin(origin) {
		return true
	}
	if origin == "" && strings.TrimSpace(r.Header.Get(ClientHeader)) == "admin" {
		return true
	}
	return false
}

// WantsRefreshCookie reports whether the response may set syntropy_refresh.
// A present Origin that is not an admin origin never sets it, even when
// X-Syntropy-Client is set. A missing Origin may set it when that header is present.
func WantsRefreshCookie(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		return IsAdminOrigin(origin)
	}
	return strings.TrimSpace(r.Header.Get(ClientHeader)) != ""
}

// PlatformClientRequest is true for an admin origin or X-Syntropy-Client.
// Cookie logout requires one of them. A cross-site form has neither.
func PlatformClientRequest(r *http.Request) bool {
	if AdminOriginRequest(r) {
		return true
	}
	return strings.TrimSpace(r.Header.Get(ClientHeader)) != ""
}

// secureCookie is false only for a plain-http admin origin (local dev on
// admin.localhost); every https or header-only caller gets Secure.
func secureCookie(r *http.Request) bool {
	return !strings.HasPrefix(r.Header.Get("Origin"), "http://")
}

// SetRefreshCookie stores the refresh token. No Domain attribute and
// SameSite=Strict: the admin host calls the API same-origin through the
// Next.js /v1 proxy, so the cookie never needs to cross sites.
func SetRefreshCookie(w http.ResponseWriter, r *http.Request, raw string, ttl time.Duration) {
	if raw == "" {
		return
	}
	sec := int(ttl.Seconds())
	if sec < 1 {
		sec = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    raw,
		Path:     RefreshCookiePath,
		MaxAge:   sec,
		HttpOnly: true,
		Secure:   secureCookie(r),
		SameSite: http.SameSiteStrictMode,
	})
}

// ClearRefreshCookie expires syntropy_refresh with the same flags used to set it.
func ClearRefreshCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     RefreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secureCookie(r),
		SameSite: http.SameSiteStrictMode,
	})
}
