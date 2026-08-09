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
		base = "http://" + base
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
	gate := html.EscapeString(base) + "/p/" + html.EscapeString(slug)
	// Full redirect with hotspot vars (MikroTik substitutes at request time)
	redirect := gate +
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

	// Also keep a JS string (same URL; MikroTik expands vars before browser sees HTML)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
  <meta http-equiv="pragma" content="no-cache" />
  <meta http-equiv="cache-control" content="no-cache" />
  <meta http-equiv="expires" content="-1" />
  <meta http-equiv="refresh" content="0;url=%s" />
  <title>Wi-Fi Login</title>
  <style>
    *{box-sizing:border-box}
    body{font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#f4f4f5;color:#18181b;
         display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0;padding:1rem}
    .box{text-align:center;max-width:22rem;padding:1.75rem;background:#fff;border-radius:1rem;
         border:1px solid #e4e4e7;box-shadow:0 8px 24px rgba(0,0,0,.06)}
    h1{font-size:1.1rem;margin:0 0 .5rem;font-weight:700}
    p{margin:.4rem 0;color:#52525b;font-size:.9rem;line-height:1.45}
    a.btn{display:inline-block;margin-top:1.1rem;padding:.85rem 1.4rem;background:#0f766e;color:#fff;
      text-decoration:none;border-radius:.75rem;font-weight:700;font-size:1rem;min-width:12rem}
    .spin{width:1.5rem;height:1.5rem;border:2px solid #e4e4e7;border-top-color:#0f766e;
      border-radius:50%%;margin:0 auto 1rem;animation:s .7s linear infinite}
    @keyframes s{to{transform:rotate(360deg)}}
  </style>
  <script>
    (function () {
      var u = %q;
      function go() {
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
    <div class="spin" aria-hidden="true"></div>
    <h1>Connecting to Wi‑Fi…</h1>
    <p>Opening the login page. If nothing happens, tap continue.</p>
    <a class="btn" href="%s">Continue</a>
  </div>
</body>
</html>
`, redirect, redirect, redirect)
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
