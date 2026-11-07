package auth

import (
	"net/http"
	"strings"
	"time"
)

const (
	// RefreshCookieName is the platform-origin refresh credential.
	// The organization app never receives it.
	RefreshCookieName = "syntropy_refresh"
	// RefreshCookiePath covers login, refresh, and logout.
	RefreshCookiePath = "/v1/auth"
	// AdminOrigin is the Vite system console. plat is minted only for this origin.
	AdminOrigin = "https://admin.syntropy.com.ng"
	// ClientHeader is required when the cookie is the only refresh credential.
	// A cross-site form cannot set it.
	ClientHeader = "X-Syntropy-Client"
)

// AdminOriginRequest reports whether this request comes from the admin origin
// (production https://admin.syntropy.com.ng or local dev/preview ports), or
// carries X-Syntropy-Client: admin when Origin is absent.
func AdminOriginRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == AdminOrigin {
		return true
	}
	if origin == "http://127.0.0.1:5173" || origin == "http://localhost:5173" ||
		origin == "http://127.0.0.1:8087" || origin == "http://localhost:8087" ||
		origin == "http://127.0.0.1:3000" || origin == "http://localhost:3000" ||
		origin == "http://127.0.0.1:3001" || origin == "http://localhost:3001" ||
		origin == "http://127.0.0.1:3005" || origin == "http://localhost:3005" {
		return true
	}
	if origin == "" && strings.TrimSpace(r.Header.Get(ClientHeader)) == "admin" {
		return true
	}
	return false
}

// WantsRefreshCookie reports whether the response may set syntropy_refresh.
// A present Origin that is not the admin origin never sets it, even when
// X-Syntropy-Client is set. A missing Origin may set it when that header is present.
func WantsRefreshCookie(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		return origin == AdminOrigin
	}
	return strings.TrimSpace(r.Header.Get(ClientHeader)) != ""
}

// PlatformClientRequest is true for the admin origin or X-Syntropy-Client.
// Cookie logout requires one of them. A cross-site form has neither.
func PlatformClientRequest(r *http.Request) bool {
	if AdminOriginRequest(r) {
		return true
	}
	return strings.TrimSpace(r.Header.Get(ClientHeader)) != ""
}

// SetRefreshCookie stores the refresh token. No Domain attribute: the browser
// keeps it for the API host the Vite app called.
func SetRefreshCookie(w http.ResponseWriter, raw string, ttl time.Duration) {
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
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
	})
}

// ClearRefreshCookie expires syntropy_refresh with the same flags used to set it.
func ClearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     RefreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
	})
}
