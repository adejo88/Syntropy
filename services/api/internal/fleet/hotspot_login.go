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

// HotspotHTMLDirectory is dedicated to the Syntropy bundle. It avoids
// overwriting factory/admin-owned files in the default hotspot directory.
const HotspotHTMLDirectory = "hotspot-syntropy"

// HotspotHTMLFiles is the html-directory set bootstrap fetches onto the NAS.
var HotspotHTMLFiles = []string{"login.html", "redirect.html", "rlogin.html", "connect.html", "alogin.html", "error.html"}

// HotspotHTML returns a named file from the captive html-directory set.
func HotspotHTML(portalBase, slug, file string) string {
	switch strings.ToLower(strings.TrimSpace(file)) {
	case "redirect.html", "rlogin.html":
		return HotspotRedirectHTML(portalBase, slug)
	case "connect.html":
		return HotspotConnectHTML(portalBase, slug)
	case "alogin.html":
		return HotspotALoginHTML(portalBase, slug)
	case "error.html":
		return HotspotErrorHTML(portalBase, slug)
	default:
		return HotspotLoginHTML(portalBase, slug)
	}
}

// HotspotLoginHTML is the HTTP splash MikroTik serves when it intercepts an
// unauthenticated request. It must work without JavaScript (old CNAs, feature
// phones) and still auto-advance modern mini-browsers to Gate.
//
// Chap vars are omitted on purpose — login-by is http-pap.
func HotspotLoginHTML(portalBase, slug string) string {
	base := NormalizePortalBase(portalBase)
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	if slug == "" {
		slug = "main"
	}
	gate := base + "/p/" + slug
	gateAttr := html.EscapeString(gate)
	// No-JS href/meta: MikroTik *-esc variants are already URL-encoded.
	// JS path below encodes the raw $(…) placeholders at click time.
	redirect := gateAttr +
		"?mac=$(mac-esc)" +
		"&ip=$(ip-esc)" +
		"&username=$(username-esc)" +
		"&link-login=$(link-login-only-esc)" +
		"&link-orig=$(link-orig-esc)" +
		"&identity=$(identity-esc)" +
		"&server-name=$(server-name-esc)" +
		"&dst=$(link-orig-esc)"

	// One $(if), not nested. A login that already carried a username and came
	// back to this page failed; refreshing to Gate makes the portal auto-connect
	// again and the two pages loop. First contact (empty username) still advances.
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <meta http-equiv="pragma" content="no-cache" />
  <meta http-equiv="cache-control" content="no-cache" />
  <meta http-equiv="expires" content="-1" />
  $(if username == "")
  <meta http-equiv="refresh" content="1;url=%s" />
  $(endif)
  <title>Syntropy — Wi-Fi Login</title>
  <style>
    body{font-family:sans-serif;background:#F2F7F5;color:#0F1D2D;text-align:center;margin:0;padding:1.5rem}
    .box{max-width:22rem;margin:2rem auto;padding:1.5rem;background:#fff;border:1px solid #e2e8f0;border-radius:1rem}
    h1{font-size:1.15rem;margin:0 0 .4rem}
    p{margin:.4rem 0;color:#64748B;font-size:.9rem;line-height:1.4}
    a.btn{display:inline-block;margin-top:1rem;padding:.85rem 1.4rem;background:#00B8A9;color:#fff;
      text-decoration:none;border-radius:.75rem;font-weight:700}
  </style>
  <script>
    (function () {
      var gate = %q;
      var posted = "$(username)";
      if (posted) return;
      function go() {
        var q = [
          "mac=" + encodeURIComponent("$(mac)"),
          "ip=" + encodeURIComponent("$(ip)"),
          "username=" + encodeURIComponent("$(username)"),
          "link-login=" + encodeURIComponent("$(link-login-only)"),
          "link-orig=" + encodeURIComponent("$(link-orig)"),
          "identity=" + encodeURIComponent("$(identity)"),
          "server-name=" + encodeURIComponent("$(server-name)"),
          "dst=" + encodeURIComponent("$(link-orig)")
        ].join("&");
        var u = gate + "?" + q;
        try { window.location.replace(u); } catch (e) { window.location.href = u; }
      }
      go();
      setTimeout(go, 400);
    })();
  </script>
</head>
<body>
  <!-- WISPr 1.0 smart-client block, served as active markup (MikroTik expands
       $(…) server-side even inside comments, but proper XML/HTML-parsing
       clients only see it outside one). The hidden wrapper keeps the XML
       text invisible to browsers; byte-scanning legacy clients find it
       either way. -->
  <div hidden>
    <?xml version="1.0" encoding="UTF-8"?>
    <WISPAccessGatewayParam xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
      <Redirect>
        <AccessProcedure>1.0</AccessProcedure>
        <AccessLocation>Syntropy</AccessLocation>
        <LocationName>$(identity)</LocationName>
        <LoginURL>$(link-login-only)</LoginURL>
        <MessageType>100</MessageType>
        <ResponseCode>0</ResponseCode>
      </Redirect>
    </WISPAccessGatewayParam>
  </div>
  <div class="box">
    <p style="font-weight:800;margin:0">Syntropy</p>
    <p style="font-size:.62rem;font-weight:700;letter-spacing:.16em;text-transform:uppercase;color:#64748B;margin:.15rem 0 1rem">WiFi Billing System</p>
    <h1>Get Internet Access</h1>
    <p>Opening the login page. If nothing happens, tap continue.</p>
    <p style="font-size:.78rem;color:#64748B;margin:.5rem 0 0">Android with <b>Private DNS</b> set to a fixed hostname? Set it to <b>Automatic</b> while using this network &mdash; strict Private DNS cannot resolve on a captive portal.</p>
    <a class="btn" href="%s">Continue</a>
  </div>
</body>
</html>
`, redirect, gate, redirect)
}

// HotspotRedirectHTML handles the hotspot root/rlogin entry before login.html.
// It emits RouterOS's 302 headers when requested and includes a no-JS fallback.
func HotspotRedirectHTML(portalBase, slug string) string {
	return `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
$(if http-status == 302)Hotspot login required$(endif)
$(if http-header == "Location")$(link-login-only)$(endif)
<meta http-equiv="refresh" content="0;url=$(link-login-only)"><title>Syntropy — Wi-Fi Login</title></head>
<body><p>Opening the Wi-Fi login page.</p><p><a href="$(link-login-only)">Continue</a></p></body></html>
`
}

// HotspotConnectHTML is served from the NAS html-directory. Gate navigates here
// over HTTP after voucher/payment so the PAP POST is same-origin to /login.
// The form action is the relative /login, not $(link-login-only): with a
// profile dns-name that variable is http://<dns-name>/login, a different
// origin from the gateway-IP page the portal opened, and it fails on phones
// that cannot resolve the name.
func HotspotConnectHTML(portalBase, slug string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <meta http-equiv="pragma" content="no-cache" />
  <title>Syntropy — Connecting</title>
  <style>
    body{font-family:sans-serif;background:#F2F7F5;color:#0F1D2D;text-align:center;margin:0;padding:1.5rem}
    .box{max-width:22rem;margin:2rem auto;padding:1.5rem;background:#fff;border:1px solid #e2e8f0;border-radius:1rem}
    h1{font-size:1.15rem;margin:0 0 .4rem}
    p{margin:.4rem 0;color:#64748B;font-size:.9rem}
    input[type=submit],button{margin-top:1rem;padding:.85rem 1.4rem;background:#00B8A9;color:#fff;
      border:0;border-radius:.75rem;font-weight:700;font-size:1rem}
    .err{color:#dc2626;font-weight:700}
  </style>
  <script>
    function synParam(n) {
      var s = document.location.search;
      var m = (new RegExp("[?&]" + n + "=([^&]*)")).exec(s);
      if (!m) return "";
      try { return decodeURIComponent(m[1].replace(/\+/g, " ")); } catch (e) { return m[1]; }
    }
    function synDst(raw) {
      // No portal dst → the NAS's own record of what this client first
      // requested ($(link-orig)), which is the device probe in the captive
      // entry path and the native auto-dismiss signal after login.
      var cand = (raw || "").trim() || "$(link-orig)";
      if (!cand) return "";
      try {
        var u = new URL(cand, document.location.href);
        var p = (u.pathname || "").replace(/\/+$/, "") || "/";
        if (p === "/login" || p === "/status" || p === "/logout" || p === "/alogin" || /connect\.html$/.test(p) || /login\.html$/.test(p)) return "";
        if (p === "/p" || p.indexOf("/p/") === 0) return "";
        if (u.protocol !== "http:" && u.protocol !== "https:") return "";
        return u.href;
      } catch (e) { return ""; }
    }
    function synConnect() {
      var f = document.forms.login;
      if (!f || f.getAttribute("data-sent") === "1") return;
      var u = synParam("username");
      var p = synParam("password");
      var d = synDst(synParam("dst") || f.dst.value);
      if (u) f.username.value = u;
      if (p) f.password.value = p;
      f.dst.value = d;
      if (f.username.value && f.password.value) {
        f.setAttribute("data-sent", "1");
        f.submit();
      } else {
        // Bug #2: show visible error instead of silently failing.
        var h = document.getElementById("syn-title");
        var m = document.getElementById("syn-msg");
        if (h) h.textContent = "Missing credentials";
        if (m) { m.textContent = "Go back to the portal and tap Connect again."; m.className = "err"; }
      }
    }
  </script>
</head>
<body onload="synConnect()">
  <div class="box">
    <h1 id="syn-title">Connecting to Wi-Fi</h1>
    <p id="syn-msg">Starting your session on this router.</p>
    <form name="login" method="post" action="/login">
      <input type="hidden" name="username" value="" />
      <input type="hidden" name="password" value="" />
      <input type="hidden" name="dst" value="$(link-orig)" />
      <input type="submit" value="Connect" />
    </form>
  </div>
</body>
</html>
`
}

// HotspotALoginHTML is shown after Access-Accept. It navigates the captive
// mini-browser to the device's OWN captive-probe URL ($(link-redirect)):
// Apple hotspot-detect.html ("Success" body), Android generate_204 (204 No
// Content), Windows connecttest.txt. That in-webview success response is the
// only deterministic signal each OS uses to auto-dismiss its captive window —
// the redirect is vendor-agnostic, with no user-agent gating. When no usable
// destination survived login (guest opened the portal directly, so no probe
// URL exists), stay on a static card: inventing an external destination would
// park the CNA on a site the OS cannot read as success. No popup= — CNA
// mini-browsers block window.open and bounce the user back to Gate.
func HotspotALoginHTML(portalBase, slug string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Syntropy — Connected</title>
  <style>
    body{font-family:sans-serif;background:#F2F7F5;color:#0F1D2D;text-align:center;margin:0;padding:1.5rem}
    .box{max-width:22rem;margin:2rem auto;padding:1.5rem;background:#fff;border:1px solid #e2e8f0;border-radius:1rem;box-shadow:0 4px 6px -1px rgba(0,0,0,0.05)}
    .check{width:44px;height:44px;margin:0 auto .75rem;background:#dcfce7;color:#15803d;border-radius:50%;display:flex;align-items:center;justify-content:center;font-size:22px;font-weight:700}
    h1{font-size:1.15rem;margin:0 0 .4rem}
    p{margin:.4rem 0;color:#64748B;font-size:.9rem;line-height:1.4}
    .btn{display:inline-block;width:100%;box-sizing:border-box;margin-top:1rem;padding:.85rem 1.4rem;background:#00B8A9;color:#fff;
      border:0;border-radius:.75rem;font-weight:700;font-size:.95rem;cursor:pointer;text-decoration:none}
  </style>
  <noscript>
    <meta http-equiv="refresh" content="0; url=$(link-redirect)" />
  </noscript>
  <script>
    (function () {
      var raw = ("$(link-redirect)").trim();
      var target = null;
      if (raw) {
        try {
          var t = new URL(raw, document.location.href);
          var p = (t.pathname || "").replace(/\/+$/, "") || "/";
          var isServlet = p === "/login" || p === "/status" || p === "/logout" || p === "/alogin" || /connect\.html$/.test(p) || /login\.html$/.test(p);
          var isPortal = p === "/p" || p.indexOf("/p/") === 0;
          if (!isServlet && !isPortal && (t.protocol === "http:" || t.protocol === "https:")) {
            target = t.href;
          }
        } catch (e) {}
      }
      if (target) {
        try {
          window.location.replace(target);
        } catch (e) {
          window.location.href = target;
        }
        return;
      }
      // No native destination survived login. Show the static card; the OS
      // re-probes on its own and the guest closes the window manually.
      function showFallback() {
        var fb = document.getElementById("syn-fallback");
        var go = document.getElementById("syn-redirecting");
        if (fb) fb.style.display = "block";
        if (go) go.style.display = "none";
      }
      if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", showFallback);
      } else {
        showFallback();
      }
    })();
  </script>
</head>
<body>
  <div id="syn-redirecting" class="box">
    <div class="check">✓</div>
    <h1>You are connected!</h1>
    <p>Internet access is now active — opening your browser&hellip;</p>
  </div>
  <div id="syn-fallback" class="box" style="display:none">
    <div class="check">✓</div>
    <h1>You are connected!</h1>
    <p>Internet access is now active on your device.</p>
    <p>Tap <b>Done</b> in the top right corner to close this window, then open any app or website.</p>
    <button class="btn" type="button" onclick="window.close()">Done &mdash; Start Browsing</button>
  </div>
</body>
</html>
`
}

// HotspotErrorHTML is shown on Access-Reject. It must not meta-refresh to Gate
// (that looped "session restored" with no internet). The manual link returns
// the customer to the portal, where the checkout phone can finish a paid
// session. HP-14: known RADIUS reject reasons map to actionable copy.
func HotspotErrorHTML(portalBase, slug string) string {
	base := NormalizePortalBase(portalBase)
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	if slug == "" {
		slug = "main"
	}
	gate := html.EscapeString(base + "/p/" + slug)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Syntropy — Sign-in failed</title>
  <style>
    body{font-family:sans-serif;background:#F2F7F5;color:#0F1D2D;text-align:center;margin:0;padding:1.5rem}
    .box{max-width:22rem;margin:2rem auto;padding:1.5rem;background:#fff;border:1px solid #e2e8f0;border-radius:1rem}
    h1{font-size:1.15rem;margin:0 0 .4rem}
    p{margin:.4rem 0;color:#64748B;font-size:.9rem;line-height:1.4}
    a.btn{display:inline-block;margin-top:1rem;padding:.85rem 1.4rem;background:#00B8A9;color:#fff;
      text-decoration:none;border-radius:.75rem;font-weight:700}
    .raw{font-size:.7rem;color:#94A3B8;margin-top:.8rem;word-break:break-word}
  </style>
</head>
<body>
  <div class="box">
    <h1 id="syn-title">Could not start your session</h1>
    <p id="syn-msg">$(error)</p>
    <p class="raw" id="syn-raw"></p>
    <a class="btn" href="%s">Back to the Wi-Fi page</a>
    <p><a href="$(link-login-only)">Try the login page again</a></p>
  </div>
  <script>
    (function () {
      var raw = "$(error)";
      var rules = [
        [/simultaneous|already logged/i,
         "This code is already in use on another device or access point. Disconnect there — or wait a few minutes — and try again."],
        [/expire/i,
         "This voucher has expired. Buy a new plan to get back online."],
        [/not found|invalid|bad password|auth/i,
         "That code was not recognised. Check it and try again, or buy a plan."],
        [/quota|limit|data/i,
         "This plan ran out of data. Buy a top-up or a new plan to continue."]
      ];
      for (var i = 0; i < rules.length; i++) {
        if (rules[i][0].test(raw)) {
          var t = document.getElementById("syn-title");
          var m = document.getElementById("syn-msg");
          var r = document.getElementById("syn-raw");
          if (t) t.textContent = "Wi-Fi sign-in failed";
          if (m) m.textContent = rules[i][1];
          if (r) r.textContent = "Detail: " + raw;
          return;
        }
      }
    })();
  </script>
</body>
</html>
`, gate)
}

// ServeHotspotFile is GET /hotspot/{slug}/{file} for bootstrap /tool fetch.
func ServeHotspotFile(portalBase string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/hotspot/")
		parts := strings.Split(path, "/")
		slug := "main"
		file := "login.html"
		if len(parts) > 0 && parts[0] != "" {
			slug = parts[0]
		}
		if len(parts) > 1 && parts[1] != "" {
			file = parts[1]
		}
		if q := r.URL.Query().Get("slug"); q != "" {
			slug = q
		}
		base := portalBase
		if b := r.URL.Query().Get("portal_base"); b != "" {
			base = b
		}
		allowed := false
		want := strings.ToLower(file)
		for _, n := range HotspotHTMLFiles {
			if n == want {
				allowed = true
				break
			}
		}
		if !allowed {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		_, _ = w.Write([]byte(HotspotHTML(base, slug, want)))
	}
}

// ServeHotspotLogin is the historical name for the login.html handler.
func ServeHotspotLogin(portalBase string) http.HandlerFunc {
	return ServeHotspotFile(portalBase)
}
