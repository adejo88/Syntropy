package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveClientIP(t *testing.T) {
	trusted, err := ParseTrustedProxies("172.16.0.0/12, 127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, remote, xff, want string
	}{
		{"untrusted peer ignores header", "203.0.113.9:5555", "1.2.3.4", "203.0.113.9"},
		{"trusted peer uses rightmost untrusted", "172.18.0.5:80", "9.9.9.9, 198.51.100.7, 172.18.0.2", "198.51.100.7"},
		{"spoofed prefix cannot win", "172.18.0.5:80", "6.6.6.6, 198.51.100.7", "198.51.100.7"},
		{"trusted peer without header", "127.0.0.1:1", "", "127.0.0.1"},
		{"garbage stops the walk", "172.18.0.5:80", "198.51.100.7, nonsense", "172.18.0.5"},
		{"no trust list", "10.0.0.1:1", "1.1.1.1", "10.0.0.1"},
	}
	for _, c := range cases {
		tr := trusted
		if c.name == "no trust list" {
			tr = nil
		}
		if got := ResolveClientIP(c.remote, c.xff, tr); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestClientIPMiddlewareRewritesRemoteAddr(t *testing.T) {
	trusted, _ := ParseTrustedProxies("172.16.0.0/12")
	var seen string
	h := ClientIP(trusted)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.RemoteAddr
		if r.Header.Get("X-Real-IP") != "" {
			t.Fatal("X-Real-IP kept")
		}
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "8.8.8.8:1234"
	req.Header.Set("X-Forwarded-For", "1.1.1.1")
	req.Header.Set("X-Real-IP", "1.1.1.1")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if seen != "8.8.8.8:0" {
		t.Fatalf("remote %s", seen)
	}
	if _, err := ParseTrustedProxies("not-a-cidr/99"); err == nil {
		t.Fatal("bad CIDR accepted")
	}
}
