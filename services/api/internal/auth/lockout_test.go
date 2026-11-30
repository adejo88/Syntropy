package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLockedAccountIsRefusedBeforePasswordCheck(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour)))
	key := accountKey(" Locked@Example.test ")
	if key != "acct:locked@example.test" {
		t.Fatalf("key %q", key)
	}
	t.Cleanup(func() { accountLockout.Reset(key) })
	for i := 0; i < 5; i++ {
		accountLockout.Record(key)
	}
	if !accountLockout.Locked(key) {
		t.Fatal("five failures did not lock the account")
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login",
		strings.NewReader(`{"email":"LOCKED@example.test","password":"whatever-password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.20:1"
	rec := httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "ACCOUNT_LOCKED") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After missing")
	}
}
