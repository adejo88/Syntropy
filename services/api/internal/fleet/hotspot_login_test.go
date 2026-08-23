package fleet

import (
	"strings"
	"testing"
)

func TestHotspotLoginHTMLBrandsSyntropy(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	for _, want := range []string{
		"Syntropy",
		"WiFi Billing System",
		"Get Internet Access",
		"#00B8A9",
		"#0F1D2D",
		`title>Syntropy — Wi-Fi Login`,
		"/p/shop",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("login.html missing %q", want)
		}
	}
	if strings.Contains(html, "Connecting to Wi‑Fi") {
		t.Fatal("splash should use the company lockup, not a generic connecting title")
	}
}

func TestHotspotLoginHTMLEncodesLinkLogin(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	if !strings.Contains(html, `encodeURIComponent("$(link-login-only)")`) {
		t.Fatal("JS redirect must encode link-login so http://{dns}/login survives the query string")
	}
	if !strings.Contains(html, `encodeURIComponent("$(mac)")`) {
		t.Fatal("JS redirect must encode mac")
	}
}

func TestHotspotLoginHTMLEncodesLinkOrigOnce(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	if !strings.Contains(html, `encodeURIComponent("$(link-orig)")`) {
		t.Fatal("JS must encode $(link-orig) once so dst survives as an http URL")
	}
	if strings.Contains(html, `encodeURIComponent("$(link-orig-esc)")`) {
		t.Fatal("JS must not encode $(link-orig-esc) — that double-encodes dst and Gate drops it")
	}
}
