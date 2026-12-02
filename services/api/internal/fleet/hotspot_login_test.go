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

// stripHTMLComments removes <!-- … --> segments so callers can assert that
// markup survives as active content (a WISPr block buried in a comment is
// invisible to XML-parsing smart clients, not just to browsers).
func stripHTMLComments(s string) string {
	var b strings.Builder
	for {
		start := strings.Index(s, "<!--")
		if start < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		end := strings.Index(s[start:], "-->")
		if end < 0 {
			return b.String() // unterminated comment: remainder is comment text
		}
		s = s[start+end+3:]
	}
}

// WISPr smart clients XML-parse the splash. Byte-scanners find the block even
// inside an HTML comment, but proper XML/HTML parsers skip comments — so the
// block must be served as active markup, wrapped in a hidden element so
// browsers do not render stray XML text.
func TestHotspotLoginHTMLWISPrServedOutsideComment(t *testing.T) {
	html := HotspotLoginHTML("https://gate.example", "shop")
	active := stripHTMLComments(html)
	for _, want := range []string{
		"<WISPAccessGatewayParam",
		"<LoginURL>$(link-login-only)</LoginURL>",
		"<MessageType>100</MessageType>",
		"<AccessProcedure>1.0</AccessProcedure>",
	} {
		if !strings.Contains(active, want) {
			t.Fatalf("WISPr XML must be served as active markup outside HTML comments; missing %q", want)
		}
	}
	if !strings.Contains(active, `<div hidden>`) {
		t.Fatal("WISPr block must be wrapped in a hidden element so browsers do not render stray XML text")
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
		`action="/login"`,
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
	// $(link-login-only) renders http://<dns-name>/login when the profile has
	// a dns-name, which is not the origin the portal navigated to (the
	// gateway IP) and needs the phone to resolve that name.
	if strings.Contains(html, "action=\"$(link-login-only)\"") {
		t.Fatal("connect.html must post to the relative /login of the origin it was served from")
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

// The captive window only auto-dismisses when the login webview itself loads
// the device's own probe URL ($(link-redirect)): Apple reads "Success" from
// captive.apple.com/hotspot-detect.html, Android reads the generate_204 204.
// The redirect must therefore be unconditional — no user-agent gate (the old
// isApple branch parked iPhones on a "Tap Done" page) and no invented
// destination (an arbitrary URL gives the OS no success signal).
func TestHotspotALoginHTMLNativeAutoClose(t *testing.T) {
	html := HotspotALoginHTML("https://gate.example", "shop")
	if !strings.Contains(html, "window.location.replace(target)") {
		t.Fatal("alogin must navigate to the carried destination so every OS closes its own captive window")
	}
	if strings.Contains(html, "isApple") {
		t.Fatal("alogin must not gate the native redirect on a user-agent — Apple included")
	}
	if strings.Contains(html, "google.com") {
		t.Fatal("alogin must never invent a destination — only the device's own probe URL closes the CNA")
	}
	if !strings.Contains(html, `id="syn-fallback"`) {
		t.Fatal("alogin needs a static fallback card for when no destination survived login")
	}
	if !strings.Contains(html, `p === "/alogin"`) {
		t.Fatal("alogin must treat its own servlet path as a dead destination, or an empty link-redirect reloads this page forever")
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
		if file == "connect.html" && !strings.Contains(body, `action="/login"`) {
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

// A portal (/p/…) or NAS-servlet destination must be submitted as empty dst so
// RouterOS falls back to its own $(link-orig) — the device probe in the
// captive entry path. Echoing the portal path back as dst would loop the CNA
// through the walled garden after login; a missing dst at all falls back to
// the same NAS default.
func TestHotspotConnectHTMLSynDstDropsUnsafeDestinations(t *testing.T) {
	html := HotspotConnectHTML("https://gate.example", "shop")
	if !strings.Contains(html, `p.indexOf("/p/") === 0) return ""`) {
		t.Fatal("synDst must drop portal paths — empty dst lets RouterOS fall back to link-orig (Bug #4)")
	}
	if !strings.Contains(html, `"$(link-orig)"`) {
		t.Fatal("synDst must fall back to the NAS link-orig when the portal carried no dst")
	}
	if !strings.Contains(html, `p === "/alogin"`) {
		t.Fatal("synDst must drop the alogin servlet path")
	}
	if !strings.Contains(html, `return ""`) {
		t.Fatal("synDst must return empty (never an unsafe URL) for guarded destinations")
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
