package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRefreshCookieFlags(t *testing.T) {
	rec := httptest.NewRecorder()
	SetRefreshCookie(rec, httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil), "refresh-value", time.Hour)
	res := rec.Result()
	raw := setCookieLine(t, res)
	assertCookieFlags(t, raw)
	c := refreshCookie(t, res)
	if c.Value == "" {
		t.Fatal("empty cookie")
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Domain != "" {
		t.Fatal("parsed cookie flags")
	}
	if c.Path != RefreshCookiePath {
		t.Fatalf("path %q", c.Path)
	}
}

func TestWantsRefreshCookieOnlyForPlatform(t *testing.T) {
	org := httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil)
	org.Header.Set("Origin", "https://syntropy.com.ng")
	if WantsRefreshCookie(org) {
		t.Fatal("syntropy.com.ng must not set the cookie")
	}
	orgHeader := httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil)
	orgHeader.Header.Set("Origin", "https://syntropy.com.ng")
	orgHeader.Header.Set(ClientHeader, "admin")
	if WantsRefreshCookie(orgHeader) {
		t.Fatal("syntropy.com.ng with X-Syntropy-Client must not set the cookie")
	}
	admin := httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil)
	admin.Header.Set("Origin", DefaultAdminOrigin)
	if !WantsRefreshCookie(admin) {
		t.Fatal("admin origin must set the cookie")
	}
	header := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil)
	header.Header.Set(ClientHeader, "admin")
	if !WantsRefreshCookie(header) {
		t.Fatal("missing Origin with client header must set the cookie")
	}
}

func TestCookieRefreshWithoutHeaderIs403(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour)))
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", DefaultAdminOrigin)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "present"})
	rec := httptest.NewRecorder()
	h.Refresh(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
}

func TestCookieRefreshFromOrgOriginDoesNotRotate(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour)))
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://syntropy.com.ng")
	req.Header.Set(ClientHeader, "admin")
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "present"})
	rec := httptest.NewRecorder()
	h.Refresh(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
	if setCookieLineOrEmpty(rec.Result()) != "" {
		t.Fatal("org-origin cookie refresh set a cookie")
	}
	if strings.Contains(rec.Body.String(), "access_token") {
		t.Fatal("org-origin cookie refresh returned an access token")
	}
}

func TestLogoutWithoutBearerClearsCookie(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour)))
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", strings.NewReader(""))
	req.Header.Set(ClientHeader, "admin")
	rec := httptest.NewRecorder()
	h.Logout(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatal("logout body")
	}
	raw := setCookieLine(t, rec.Result())
	assertCookieFlags(t, raw)
	if !strings.Contains(raw, "Max-Age=0") {
		t.Fatal("cookie was not cleared")
	}
}

func TestLogoutCookieWithoutClientDoesNotRevoke(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour)))
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", strings.NewReader(""))
	req.Header.Set("Origin", "https://syntropy.com.ng")
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "present"})
	rec := httptest.NewRecorder()
	h.Logout(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
	if setCookieLineOrEmpty(rec.Result()) != "" {
		t.Fatal("cross-site logout cleared the cookie")
	}
}

func setCookieLineOrEmpty(res *http.Response) string {
	for _, line := range res.Header.Values("Set-Cookie") {
		if strings.HasPrefix(line, RefreshCookieName+"=") {
			return line
		}
	}
	return ""
}

func setCookieLine(t *testing.T, res *http.Response) string {
	t.Helper()
	for _, line := range res.Header.Values("Set-Cookie") {
		if strings.HasPrefix(line, RefreshCookieName+"=") {
			return line
		}
	}
	t.Fatal("missing syntropy_refresh Set-Cookie")
	return ""
}

func refreshCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if c.Name == RefreshCookieName {
			return c
		}
	}
	t.Fatal("parsed cookie missing")
	return nil
}

func assertCookieFlags(t *testing.T, raw string) {
	t.Helper()
	if !strings.Contains(raw, "HttpOnly") {
		t.Fatal("HttpOnly missing")
	}
	if !strings.Contains(raw, "Secure") {
		t.Fatal("Secure missing")
	}
	if !strings.Contains(raw, "SameSite=Strict") {
		t.Fatal("SameSite=Strict missing")
	}
	if strings.Contains(strings.ToLower(raw), "domain=") {
		t.Fatal("Domain attribute must be absent")
	}
	if !strings.Contains(raw, "Path="+RefreshCookiePath) {
		t.Fatal("Path does not cover refresh and logout")
	}
}
