package fleet

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// NormalizePortalBase ensures captive browsers can load the Gate.
// Bare-IP / private deployments must use HTTP — CNA mini-browsers reject self-signed HTTPS.
func NormalizePortalBase(portalBase string) string {
	base := strings.TrimRight(strings.TrimSpace(portalBase), "/")
	if base == "" {
		return "http://localhost"
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		if ip := net.ParseIP(base); ip != nil || base == "localhost" {
			base = "http://" + base
		} else {
			base = "https://" + base
		}
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	host := u.Hostname()
	if host == "" {
		return base
	}
	// Prefer HTTP for raw IPs (typical Contabo bare-IP VPS with tls internal)
	if ip := net.ParseIP(host); ip != nil && u.Scheme == "https" {
		u.Scheme = "http"
		return strings.TrimRight(u.String(), "/")
	}
	return strings.TrimRight(base, "/")
}

// HotspotLoginHTML returns MikroTik login.html that redirects clients to Syntropy Gate.
// MikroTik expands $(mac), $(ip), $(link-login-only), $(chap-id), $(chap-challenge) at serve time.
//
// Served at GET /hotspot/{slug}/login.html and fetched onto the router by bootstrap.
func HotspotLoginHTML(portalBase, slug string) string {
	base := NormalizePortalBase(portalBase)
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	if slug == "" {
		slug = "main"
	}
	// Escaped for HTML attributes only — do NOT escape MikroTik $(…) placeholders.
	gate := base + "/p/" + slug
	gateAttr := html.EscapeString(gate)
	// Meta/href fallback (CNA). JS path below encodes query values at click time.
	redirect := gateAttr +
		"?mac=$(mac)" +
		"&ip=$(ip)" +
		"&username=$(username)" +
		"&link-login=$(link-login-only)" +
		"&link-orig=$(link-orig-esc)" +
		"&identity=$(identity)" +
		"&server-name=$(server-name)" +
		"&chap-id=$(chap-id)" +
		"&chap-challenge=$(chap-challenge)" +
		"&dst=$(link-orig-esc)"

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
  <meta http-equiv="pragma" content="no-cache" />
  <meta http-equiv="cache-control" content="no-cache" />
  <meta http-equiv="expires" content="-1" />
  <meta http-equiv="refresh" content="0;url=%s" />
  <title>Syntropy — Wi-Fi Login</title>
  <style>
    *{box-sizing:border-box}
    body{font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#F2F7F5;color:#0F1D2D;
         display:flex;min-height:100dvh;align-items:center;justify-content:center;margin:0;padding:1rem}
    .box{text-align:center;max-width:22rem;width:100%%;padding:1.75rem 1.5rem;background:#fff;border-radius:1rem;
         border:1px solid #e2e8f0;box-shadow:0 8px 24px rgba(15,29,45,.06)}
    .brand{display:flex;align-items:center;justify-content:center;gap:.7rem;margin:0 0 1.15rem}
    .brand svg{width:2.4rem;height:2.4rem;flex-shrink:0}
    .brand-name{font-size:1.25rem;font-weight:800;letter-spacing:-.02em;color:#0F1D2D;margin:0;line-height:1.1}
    .brand-tag{margin:.15rem 0 0;font-size:.62rem;font-weight:700;letter-spacing:.16em;text-transform:uppercase;color:#64748B}
    h1{font-size:1.15rem;margin:0 0 .4rem;font-weight:700}
    p{margin:.35rem 0;color:#64748B;font-size:.9rem;line-height:1.45}
    a.btn{display:inline-block;margin-top:1.1rem;padding:.85rem 1.4rem;background:#00B8A9;color:#fff;
      text-decoration:none;border-radius:.75rem;font-weight:700;font-size:1rem;min-width:12rem}
    .spin{width:1.5rem;height:1.5rem;border:2px solid #e2e8f0;border-top-color:#00B8A9;
      border-radius:50%%;margin:0 auto 1rem;animation:s .7s linear infinite}
    @keyframes s{to{transform:rotate(360deg)}}
  </style>
  <script>
    (function () {
      var gate = %q;
      function go() {
        var q = [
          "mac=" + encodeURIComponent("$(mac)"),
          "ip=" + encodeURIComponent("$(ip)"),
          "username=" + encodeURIComponent("$(username)"),
          "link-login=" + encodeURIComponent("$(link-login-only)"),
          "link-orig=" + encodeURIComponent("$(link-orig)"),
          "identity=" + encodeURIComponent("$(identity)"),
          "server-name=" + encodeURIComponent("$(server-name)"),
          "chap-id=" + encodeURIComponent("$(chap-id)"),
          "chap-challenge=" + encodeURIComponent("$(chap-challenge)"),
          "dst=" + encodeURIComponent("$(link-orig)")
        ].join("&");
        var u = gate + "?" + q;
        try { window.location.replace(u); } catch (e) { window.location.href = u; }
      }
      go();
      setTimeout(go, 300);
      setTimeout(go, 1200);
    })();
  </script>
</head>
<body>
  <div class="box">
    <div class="brand">
      <svg viewBox="0 0 64 64" aria-hidden="true">
        <defs>
          <linearGradient id="syn" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse">
            <stop offset="0" stop-color="#0EA5E9"/>
            <stop offset="0.45" stop-color="#00B8A9"/>
            <stop offset="1" stop-color="#8DC63F"/>
          </linearGradient>
        </defs>
        <path fill="none" stroke="url(#syn)" stroke-width="5.2" stroke-linecap="round"
          d="M22 18c10-8 24-6 30 4"/>
        <path fill="none" stroke="url(#syn)" stroke-width="5.2" stroke-linecap="round"
          d="M20 26c8-6.5 19-5 24.5 3"/>
        <path fill="none" stroke="url(#syn)" stroke-width="6.2" stroke-linecap="round"
          d="M16 36c4-12 18-16 26-6 6 8-2 16-12 16-10 0-14-8-8-14 4-4 12-3 16 3 3 5 1 12-6 14"/>
      </svg>
      <div style="text-align:left">
        <p class="brand-name">Syntropy</p>
        <p class="brand-tag">WiFi Billing System</p>
      </div>
    </div>
    <div class="spin" aria-hidden="true"></div>
    <h1>Get Internet Access</h1>
    <p>Opening the login page. If nothing happens, tap continue.</p>
    <a class="btn" href="%s">Continue</a>
  </div>
</body>
</html>
`, redirect, gate, redirect)
}

// ServeHotspotLogin is an http.HandlerFunc for GET /hotspot/{slug}/login.html
func ServeHotspotLogin(portalBase string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/hotspot/")
		parts := strings.Split(path, "/")
		slug := "main"
		if len(parts) > 0 && parts[0] != "" {
			slug = parts[0]
		}
		if q := r.URL.Query().Get("slug"); q != "" {
			slug = q
		}
		base := portalBase
		if b := r.URL.Query().Get("portal_base"); b != "" {
			base = b
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		_, _ = w.Write([]byte(HotspotLoginHTML(base, slug)))
	}
}
