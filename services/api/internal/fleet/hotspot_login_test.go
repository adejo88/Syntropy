package fleet

import (
	"net/http"
	"net/http/httptest"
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

func TestHotspotLoginHTMLNoJSUsesEscapedVars(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	if !strings.Contains(html, "mac=$(mac-esc)") {
		t.Fatal("no-JS href/meta must use $(mac-esc) so old CNAs can follow Continue")
	}
	if !strings.Contains(html, "link-login=$(link-login-only-esc)") {
		t.Fatal("no-JS href must use $(link-login-only-esc) — raw http:// in the query breaks the URL")
	}
	if !strings.Contains(html, `content="1;url=`) {
		t.Fatal("unauthenticated splash meta refresh must send the CNA to Gate")
	}
	// One guard only. A login that already has a username and is shown this
	// page again must not refresh back to Gate — that looped "session restored"
	// with "connecting". Nested $(if) still breaks the CNA splash.
	if strings.Count(html, "$(if ") != 1 || !strings.Contains(html, `$(if username == "")`) {
		t.Fatal("login.html must guard the Gate refresh with a single username check")
	}
}

func TestHotspotLoginHTMLWISPr(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	if !strings.Contains(html, "WISPAccessGatewayParam") {
		t.Fatal("login.html must include WISPr so older clients discover the NAS login URL")
	}
	if !strings.Contains(html, "<LoginURL>$(link-login-only)</LoginURL>") {
		t.Fatal("WISPr LoginURL must be the NAS PAP endpoint")
	}
}

func TestHotspotLoginHTMLOmitsChap(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	if strings.Contains(html, "chap-id") || strings.Contains(html, "chap-challenge") {
		t.Fatal("Gate must not receive chap-id/challenge — that makes it hash PAP passwords")
	}
}

func TestHotspotConnectHTMLSameOriginPAP(t *testing.T) {
	html := HotspotConnectHTML("https://gate.example", "shop")
	for _, want := range []string{
		`method="post"`,
		`action="$(link-login-only)"`,
		`name="username"`,
		`name="password"`,
		`name="dst"`,
		`synParam("username")`,
		`f.submit()`,
		`$(link-orig)`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("connect.html missing %q", want)
		}
	}
	if strings.Contains(html, "chap-id") {
		t.Fatal("connect.html must be PAP only")
	}
	if strings.Contains(html, "popup") {
		t.Fatal("connect.html must not set popup")
	}
}

func TestHotspotALoginHTMLNoPopup(t *testing.T) {
	html := HotspotALoginHTML("https://gate.example", "shop")
	if strings.Contains(html, "window.open") || strings.Contains(html, "popup") {
		t.Fatal("alogin must not open a popup — CNA blocks it")
	}
	if !strings.Contains(html, "$(link-redirect)") {
		t.Fatal("alogin must follow dst/link-redirect")
	}
	if strings.Contains(html, `/p/shop/stats`) {
		t.Fatal("alogin must not route to stats dashboard")
	}
	if !strings.Contains(html, `Done &mdash; Start Browsing`) {
		t.Fatal("alogin must have Done &mdash; Start Browsing button")
	}
}

func TestHotspotErrorHTMLDoesNotBounceToGate(t *testing.T) {
	html := HotspotErrorHTML("https://gate.example", "shop")
	if strings.Contains(html, "http-equiv=\"refresh\"") {
		t.Fatal("error.html must not auto-redirect (that loops session-restored with no internet)")
	}
	if !strings.Contains(html, "$(link-login-only)") {
		t.Fatal("error.html should offer a retry on the NAS")
	}
	if !strings.Contains(html, "https://gate.example/p/shop") {
		t.Fatal("error.html must link back to this slug's portal so a paid phone can recover")
	}
}

func TestServeHotspotFile(t *testing.T) {
	h := ServeHotspotFile("https://gate.example")
	for _, file := range []string{"login.html", "connect.html", "alogin.html", "error.html"} {
		req := httptest.NewRequest(http.MethodGet, "/hotspot/shop/"+file, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s: status %d", file, rec.Code)
		}
		body := rec.Body.String()
		if file == "login.html" && !strings.Contains(body, "/p/shop") {
			t.Fatal("login.html must point at this slug's Gate")
		}
		if file == "connect.html" && !strings.Contains(body, "$(link-login-only)") {
			t.Fatal("connect.html must post to NAS login")
		}
		if file == "alogin.html" && !strings.Contains(body, "$(link-redirect)") {
			t.Fatal("alogin.html must route to link-redirect")
		}
		if file == "alogin.html" && strings.Contains(body, "/p/shop/stats") {
			t.Fatal("alogin.html must not contain stats dashboard")
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/hotspot/shop/evil.html", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("unknown file should 404, got %d", rec.Code)
	}
}

func TestHotspotConnectHTMLBug2MissingCredentialsVisibleError(t *testing.T) {
	html := HotspotConnectHTML("https://gate.example", "shop")
	if !strings.Contains(html, "Missing credentials") {
		t.Fatal("connect.html must show visible 'Missing credentials' header on missing parameters (Bug #2)")
	}
	if !strings.Contains(html, "Go back to the portal and tap Connect again") {
		t.Fatal("connect.html must instruct user to go back to portal on missing credentials (Bug #2)")
	}
}

func TestHotspotALoginHTMLBug4WalledGardenPathFilter(t *testing.T) {
	html := HotspotALoginHTML("https://gate.example", "shop")
	if !strings.Contains(html, `p.indexOf("/p/") === 0`) {
		t.Fatal("alogin.html must filter out /p/ portal paths to avoid parking CNA on walled garden (Bug #4)")
	}
	if !strings.Contains(html, `p === "/login"`) || !strings.Contains(html, `p === "/status"`) {
		t.Fatal("alogin.html must filter servlet paths (Bug #4)")
	}
}

func TestNormalizePortalBase(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"", "http://localhost"},
		{"localhost", "http://localhost"},
		{"192.168.88.1", "http://192.168.88.1"},
		{"https://192.168.88.1", "http://192.168.88.1"},
		{"gate.syntropy.io", "https://gate.syntropy.io"},
		{"https://gate.syntropy.io", "https://gate.syntropy.io"},
		{"http://gate.syntropy.io", "http://gate.syntropy.io"},
	}
	for _, tc := range tests {
		got := NormalizePortalBase(tc.input)
		if got != tc.want {
			t.Errorf("NormalizePortalBase(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
