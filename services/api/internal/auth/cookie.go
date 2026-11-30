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

// AdminOriginRequest reports Origin https://admin.syntropy.com.ng.
func AdminOriginRequest(r *http.Request) bool {
	return r.Header.Get("Origin") == AdminOrigin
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
