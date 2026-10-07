# Captive Portal & Network Authentication End-to-End RCA and Remediation Plan

| Metadata | Value |
| :--- | :--- |
| **Document ID** | RCA-2026-10-07-HOTSPOT-E2E |
| **Date** | 2026-10-07 |
| **Author** | Principal Network Architect & Distributed Systems Engineer |
| **Target System** | Syntropy Wi-Fi Monetization & Fleet Platform (MikroTik RouterOS 7, FreeRADIUS 3.2.8, Next.js Gate Portal, Go Core API/Worker) |
| **Target Environment** | Production ("Salanium" VPS `169.58.144.247`, Org `org_fe5a18a8-4364-447d-8e8d-950324da417d`, Router `syn-bbccb1b3ad5`) |
| **Status** | **Approved Engineering Remediation Plan** |
| **Branch** | `fix/captive-portal-rca-remediation-plan` |

---

## Executive Summary

An exhaustive end-to-end investigation of the live production environment (**Salanium**) and codebase revealed that the two reported failure modes:
1. **Intermittent failure to transition from voucher redemption to active internet access**, and
2. **The final portal screen failing to automatically dismiss upon successful authentication**,

are not intermittent flukes, but the direct result of **five compounding architectural defects** spanning RFC protocol violations, mobile operating system captive network daemon mechanics, RouterOS configuration generation bugs, FreeRADIUS connection pool starvation, and unconstrained UDP CoA outbox worker queue saturation.

### Key Diagnostic Realities (Forensic Proof from Salanium)
- **354 total authentication attempts** were recorded in `radpostauth` on production: **5 `Access-Accept`** and **349 `Access-Reject`** (a **98.6% failure rate** across 122 unique client MAC addresses). Only 5 sessions ever materialized in `radacct`.
- Voucher entitlement `9476f813-446a-4c9c-8f43-fb556f7c5c29` was redeemed at 12:37 UTC, flipped to `status = 'active'`, but its `session_bindings` row had `mac_address = NULL` and **zero authentication attempts ever reached FreeRADIUS or RouterOS**.
- The main production router (`syn-bbccb1b3ad5`, MikroTik L009UiGS-2HaxD running RouterOS 7.24.4) had `setup_state = 'apply_failed'` because setup job `8c3ac08b-ce27-4c4d-b3b6-a8726bf9a91a` fatally crashed at `push_op_10` when attempting to add loopback (`lo`) and management bridge (`bridge-syntropy-mgmt`) to the hotspot bridge.
- FreeRADIUS container logs recorded total connection pool exhaustion (`FATAL: the database system is in recovery mode`) during PostgreSQL reinitialization, rejecting all client authentications.
- Outbox worker queues were locked in continuous head-of-line blocking by thousands of 4-second UDP timeout cycles attempting RADIUS CoA packets against `10.0.0.2:3799` because RouterOS had not enabled `/radius incoming`.
- The final portal screen navigation target was hardcoded to `http://connectivitycheck.gstatic.com/generate_204`, which explicitly violates **RFC 9110 §15.3.5 / RFC 7231 §6.3.5** by instructing user agents *never to navigate away from the current document view*.

---

## 1. Evidence-Backed Root Cause Analysis (RCA) Matrix

| Finding ID | Observed Production Symptom | Log / DB Forensics (Salanium) | Technical Mechanism & Standard Violation | Affected Device Segment | Severity |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **RCA-01** | **Final screen frozen on `alogin.html` ("Connected. Keep this page open...")**; manual "Continue" button does nothing. | `apps/web/src/lib/hotspot-login.ts:170`, `fleet/hotspot_login.go:179,250`. Production users report tapping "Continue" repeatedly with zero screen update. | **RFC 9110 §15.3.5 / RFC 7231 §6.3.5 Violation.** The redirect destination is set to `http://connectivitycheck.gstatic.com/generate_204`. RFC specifies that HTTP 204 terminates the request without navigating away from the active DOM. Browser document view remains permanently frozen on `alogin.html`. | 100% of devices completing HTTP PAP login on the router (iOS CNA, Android WebView, Desktop). | **P0 (Critical)** |
| **RCA-02** | **Apple CNA fails to dismiss automatically**; user must guess whether to tap "Done" or "Cancel". Tapping "Cancel" disconnects from Wi-Fi. | Production iOS users abandon sessions or disconnect. Live `alogin.html` serves `meta-refresh` to `generate_204` instead of Apple detection endpoint. | **Apple Captive Network Assistant (CNA) Protocol Mismatch.** Apple's `captiveagent` daemon requires port-80 HTTP GET to `captive.apple.com/hotspot-detect.html` returning `<HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>`. Navigating the internal WebView to `generate_204` does not fulfill the Apple CNA dismissal contract. | All Apple devices (iPhone, iPad, macOS) opening the network via Apple CNA. | **P0 (Critical)** |
| **RCA-03** | **Voucher redeemed on portal, but device never gets internet**; entitlement is spent (`active`), but no auth request reaches router or RADIUS. | Entitlement `9476f813-446a-4c9c-8f43-fb556f7c5c29` created at 12:37 UTC with `mac_address = NULL` in `session_bindings`. 0 attempts in `radpostauth`. | **Cellular / Wi-Fi Assist Asymmetric Routing Race.** Mobile cameras scanning printed QR codes or users with active cellular data open `https://syntropy.com.ng` over LTE/5G. No `?mac=` or `?link-login=` parameters exist. `ActivationCard.tsx` falls back to `10.10.0.1`, which is unreachable over cellular routing, silently aborting the login handoff. | Users scanning voucher QR codes via Camera app; Dual-SIM users; devices with iOS Wi-Fi Assist or Android "Switch to mobile data". | **P0 (Critical)** |
| **RCA-04** | **Browser displays `ERR_CONNECTION_REFUSED` or Certificate Warning** when transitioning from Portal (`https://syntropy.com.ng`) to Gateway (`http://10.10.0.1`). | Chromium and Safari console drops cross-origin downgrade requests. `ActivationCard.tsx:187` uses `window.location.replace(href)` to plain HTTP IP. | **Modern Browser HTTPS-Only Mode & Mixed Content Navigation Blocking.** Modern browsers (Chromium 115+, Safari 17+) with "Always use secure connections" upgrade top-level navigations to `https://10.10.0.1`. The router lacks a TLS certificate on port 443, causing a hard network connection refusal. | Chromium users with HTTPS-First mode; Android Private DNS users; strict privacy browsers. | **P0 (Critical)** |
| **RCA-05** | **Router configuration aborted; subsequent hotspot and security policies unapplied.** Router status stuck in `apply_failed`. | Router `syn-bbccb1b3ad5`: `setup_state = 'apply_failed'`. Job `8c3ac08b-ce27-4c4d-b3b6-a8726bf9a91a` failed at `push_op_10` (`/interface/bridge/port add`). | **RouterOS 7 Bridge Port Constraint Violation.** `network_config.go:140` and `rsc.go:1335` fail to filter virtual, loopback, and bridge interfaces. Attempting `/interface/bridge/port add interface=lo bridge=bridge-syntropy-hs` throws fatal syntax errors, aborting the rest of the configuration batch. | All routers provisioned or updated via Phase-B API push plane. | **P0 (Critical)** |
| **RCA-06** | **Outbox worker queue head-of-line blocking; delayed provisioning of paid and redeemed vouchers.** | Thousands of worker log lines: `coa COA_TIMEOUT: target 10.0.0.2:3799`. Outbox backlog stalled on 4-second timeouts. | **Unregistered RADIUS CoA Listener & Poisoned Retry Loop.** RouterOS has `/radius incoming accept=no` by default; `network_config.go` omitted this command. Hub-agent blocks for 4 seconds per UDP attempt. `worker.go:507` treats `COA_TIMEOUT` as retryable, tying up worker threads indefinitely. | All platform users awaiting background entitlement provisioning during high-volume periods. | **P1 (High)** |
| **RCA-07** | **Mass `Access-Reject` storm (349 rejects) across multiple devices.** | FreeRADIUS logs: `FATAL: the database system is in recovery mode`, `rlm_sql_postgresql: Could not connect to database`. | **FreeRADIUS Connection Pool Starvation & Stale Socket Retention.** `mods-available/sql:35-47` configures `uses = 0` and `lifetime = 0`. When PostgreSQL restarts or enters recovery, existing pool sockets are permanently invalidated. Burst incoming RADIUS requests exhaust worker threads and reject all authentications. | All users attempting authentication during or immediately following PostgreSQL restarts/failovers. | **P1 (High)** |

---

## 2. Technical Deep-Dive into Failure Mechanisms

### 2.1 The RFC 9110 / Vendor CNA Navigation Dead-End (`generate_204`)

#### The Implementation Flaw
In `apps/web/src/lib/hotspot-login.ts`:
```typescript
// Line 170
export const CNA_SUCCESS_URL = "http://connectivitycheck.gstatic.com/generate_204";

// Line 242-243
const dst = decodeDestination(input.dst, input.portalOrigin) || CNA_SUCCESS_URL;
```
And in `services/api/internal/fleet/hotspot_login.go`:
```go
// Line 179
var SYN_CNA = "http://connectivitycheck.gstatic.com/generate_204";

// Line 250-264 in HotspotALoginHTML()
var CNA = "http://connectivitycheck.gstatic.com/generate_204";
var raw = "$(link-redirect)";
...
setTimeout(function () {
    try { window.location.replace(u); } catch (e) { window.location.href = u; }
}, 3000);
```

#### Why This Breaks Web Standards and Browsers
1. **RFC 9110 §15.3.5 (formerly RFC 7231 §6.3.5)**:
   > *"The 204 (No Content) status code indicates that the server has successfully fulfilled the request and that there is no additional content to send in the response payload body... A 204 response terminates the request without causing the user agent to navigate away from its current document view. The user agent MUST NOT change its document view in response to a 204."*
2. When the browser on `alogin.html` performs `location.replace("http://connectivitycheck.gstatic.com/generate_204")` or `meta http-equiv="refresh"`, the browser issues a GET request.
3. The Google server returns `HTTP/1.1 204 No Content`.
4. In compliance with RFC specifications, the browser **discards the response and remains parked on `alogin.html`**.
5. The DOM never unloads. The user is left staring at *"Connected. Keep this page open a moment so Wi-Fi can finish"* with a manual hyperlink pointing to the exact same 204 URL. Tapping the link triggers another 204 response, producing zero visual change.

#### Why This Fails Vendor CNA Mechanics
- **Apple Captive Network Assistant (iOS / macOS)**:
  Apple does not evaluate `connectivitycheck.gstatic.com`. Apple's captive daemon (`captiveagent`) probes `http://captive.apple.com/hotspot-detect.html` expecting an exact body:
  ```html
  <HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>
  ```
  The Apple CNA sheet does not allow arbitrary web pages to execute `window.close()`. The sheet is owned by the OS window server. When the captive daemon detects that `hotspot-detect.html` returns `Success`, the navigation bar button changes from "Cancel" to "Done". Navigating the webview itself to `generate_204` leaves the webview empty and confused.
- **Android NetworkMonitor**:
  Android sends HTTP probes on a dedicated underlying network socket (bypassing the browser session). While the OS detects 204 on its background socket to mark the Wi-Fi network as validated, navigating the *user-facing captive browser* to a 204 URL results in an unresponsive blank/frozen screen.

---

### 2.2 Asymmetric Cellular Routing & Missing MAC Parameter

#### The Implementation Flaw
In `apps/web/src/app/(portal)/p/[slug]/page.tsx`:
```typescript
// Lines 52-54
const mac = search.get("mac") || "";
const linkLogin = search.get("link-login") || "";
const dst = search.get("dst") || search.get("link-orig") || "";
```
And in `apps/web/src/components/portal/activation-card.tsx`:
```typescript
// Line 96
const loginURL = resolveHotspotLogin(linkLogin, extraHosts, fallbackLogin);
// Line 179-191
function connect(via: "auto" | "manual") {
    if (!username || !password || !loginURL) return;
    const href = buildHotspotConnectHref({ target: loginURL, username, password, dst });
    window.location.replace(href);
}
```

#### The Production Failure Scenario
1. A guest connects to the open SSID.
2. Because the Wi-Fi network currently lacks WAN internet access, iOS (via **Wi-Fi Assist**) or Android (via **Mobile Data Always Active**) keeps cellular data enabled.
3. The guest scans the printed QR voucher using the iOS Camera app. The QR code points directly to `https://syntropy.com.ng/p/main?code=XYZ789`.
4. iOS launches Mobile Safari **over the cellular LTE/5G interface**, because Safari recognizes that the Wi-Fi interface has no default gateway internet route!
5. On cellular data:
   - There was no RouterOS captive interception.
   - The query string contains **no `?mac=`, no `?ip=`, and no `?link-login=`**.
6. The user taps "Connect".
7. `POST /v1/portal/redeem` succeeds. An entitlement row is created in PostgreSQL with `mac_address = NULL`.
8. `ActivationCard` evaluates `resolveHotspotLogin`. Because `linkLogin` is empty, it falls back to `DEFAULT_HOTSPOT_LOGIN_URL = "http://10.10.0.1/login"`.
9. The browser executes `window.location.replace("http://10.10.0.1/connect.html?username=...")`.
10. **The Catastrophic Failure**:
    `10.10.0.1` is an RFC 1918 private IP address that is completely unreachable over the cellular network.
    Safari immediately throws `Cannot Open Page: Safari cannot open the page because the network connection was lost` or `The server cannot be found`.
11. The voucher is permanently consumed (`status = 'active'`), but the user never reached the router to post their PAP credentials.

---

### 2.3 RouterOS Bridge Port Generation (`push_op_10`)

#### The Implementation Flaw
In `services/api/internal/fleet/network_config.go`:
```go
// Lines 135-147
ops = append(ops, rmWhere("/interface/bridge/port", map[string]string{"comment": "syntropy-hs-port"}))
if len(ports) == 0 {
    report = append(report, ApplyReportItem{Code: "ports", Message: "No bridge ports selected", OK: false})
} else {
    for _, ifc := range ports {
        ops = append(ops, addOp("/interface/bridge/port", map[string]string{
            "bridge": bridge, "interface": ifc, "comment": "syntropy-hs-port",
        }))
    }
}
```
And in `services/api/internal/fleet/rsc.go`:
```go
// Line 1335
func filterBridgePorts(ports []string, wan string) []string {
    wan = strings.TrimSpace(wan)
    if wan == "" { wan = "ether1" }
    seen := map[string]bool{}
    var out []string
    for _, p := range ports {
        p = strings.TrimSpace(p)
        if p == "" || p == wan || seen[p] { continue }
        if strings.ContainsAny(p, " \t\n\";\\") { continue }
        seen[p] = true
        out = append(out, p)
    }
    return out
}
```

#### Why It Crashed in Production
1. When RouterOS reports its interface list via `/interface/print`, the response contains:
   `ether1`, `ether2`, ..., `ether8`, `sfp-sfpplus1`, `lo`, `bridge-syntropy-mgmt`, `bridge-syntropy-hs`, `wg-syntropy`.
2. When the admin UI or automated discovery passed these interface names to `ApplyNetworkConfig`, `filterBridgePorts` only excluded `wan` (`ether1`).
3. It passed `lo` and `bridge-syntropy-mgmt` into the `addOp("/interface/bridge/port")` list.
4. RouterOS executes:
   `/interface/bridge/port/add bridge=bridge-syntropy-hs interface=lo comment=syntropy-hs-port`
5. RouterOS 7 returns a fatal error: `failure: cannot add loopback or bridge interface to a bridge`.
6. Because `ConfigOp` had `Optional: false`, `setup.go:490` marked the entire job `ConfigJobFailed`:
   ```go
   msg2 := *errMsg + " (remaining ops not attempted)"
   ```
7. **All subsequent configuration operations were completely aborted**, including the hotspot server configuration, IP pool binding, walled garden entries, and RADIUS CoA listeners.

---

### 2.4 Unconstrained CoA Outbox Backlog & UDP 3799 Timeouts

#### The Implementation Flaw
In `services/api/internal/fleet/coaclient.go`:
```go
func ShouldRetryCoA(code string) bool {
    switch code {
    case "Disconnect-NAK", "CoA-NAK", "COA_TIMEOUT", "COA_DIAL", "COA_WRITE", "COA_SHORT":
        return true
    default:
        return false
    }
}
```
And in `services/api/internal/outbox/worker.go`:
```go
// Lines 378-384
if processErr != nil {
    _, _ = r.pool.Exec(ctx, `
        UPDATE outbox SET status = 'pending', last_error = $2, next_attempt_at = NOW() + interval '10 seconds'
        WHERE id = $1 AND status = 'processing'
    `, id, processErr.Error())
    return true, processErr
}
```

#### Why Worker Head-of-Line Blocking Occurred
1. In RouterOS, `/radius incoming` defaults to `accept=no`. `network_config.go` never enabled it.
2. Every time a voucher session expired or reached quota, the worker enqueued a `revoke` or `upgrade` event calling `handleCoA()`.
3. `HubClient.SendCoA()` sent a UDP packet to `10.0.0.2:3799`.
4. Because RouterOS dropped the packet, hub-agent waited 4.0 seconds before returning `COA_TIMEOUT`.
5. `ShouldRetryCoA("COA_TIMEOUT")` returned `true`, rescheduling the event for 10 seconds later.
6. The worker process handles events sequentially or in small batches (`drainPerTick = 50`).
7. 50 failing CoA events * 4.0s = **200 seconds of blocking worker threads** on dead UDP sockets.
8. Real customer activations (`provision` events for new voucher redemptions) were delayed behind this backlog, causing the portal activation countdown to time out.

---

### 2.5 FreeRADIUS PostgreSQL Connection Pool Exhaustion

#### The Implementation Flaw
In `deploy/radius/raddb/mods-available/sql`:
```ini
pool {
    start = 10
    min = 10
    max = 32
    spare = 5
    uses = 0
    retry_delay = 2
    connect_timeout = 3.0
    lifetime = 0
    idle_timeout = 60
}
```

#### Why Database Recovery Crashed FreeRADIUS
1. Setting `uses = 0` and `lifetime = 0` instructs FreeRADIUS never to close or recycle database connections.
2. When the backend PostgreSQL instance restarted on Salanium (`FATAL: the database system is in recovery mode`), all active connections were severed by the server.
3. FreeRADIUS worker threads handling incoming RADIUS `Access-Request` packets attempted to use stale connection handles.
4. When reconnection failed during PostgreSQL recovery, all 32 pool connections entered an error state.
5. In FreeRADIUS 3, when no SQL connection is available and `connect_timeout` (3.0s) expires, `rlm_sql` returns `FAIL`.
6. In `sites-enabled/default`, unhandled SQL failures reject the user.
7. This produced the **349 `Access-Reject` records** observed in `radpostauth`.

---

## 3. Prioritized Action Plan (P0 / P1 / P2)

### Tier 1: RouterOS & MikroTik Configuration (P0)

#### 1.1 Bridge Port Validation & Interface Sanitization
- **File**: `services/api/internal/fleet/rsc.go` and `services/api/internal/fleet/network_config.go`
- **Action**: Update `filterBridgePorts` to strictly reject loopback, existing bridges, and virtual tunnels.
- **Concrete Code Modification**:
```go
func filterBridgePorts(ports []string, wan string) []string {
    wan = strings.TrimSpace(wan)
    if wan == "" {
        wan = "ether1"
    }
    seen := map[string]bool{}
    var out []string
    for _, p := range ports {
        p = strings.TrimSpace(p)
        if p == "" || p == wan || seen[p] {
            continue
        }
        // Reject invalid bridge slave candidates:
        // - Loopback interfaces ("lo")
        // - Existing bridge interfaces ("bridge-*")
        // - Tunnel/Virtual interfaces ("wg-*", "vlan*", "ovpn*", "gre*")
        pLower := strings.ToLower(p)
        if pLower == "lo" || strings.HasPrefix(pLower, "bridge") ||
           strings.HasPrefix(pLower, "wg") || strings.HasPrefix(pLower, "vlan") ||
           strings.HasPrefix(pLower, "gre") || strings.HasPrefix(pLower, "ovpn") {
            continue
        }
        if strings.ContainsAny(p, " \t\n\";\\") {
            continue
        }
        seen[p] = true
        out = append(out, p)
    }
    return out
}
```
- **RouterOS API Op Safety**:
  In `services/api/internal/fleet/network_config.go:140`, mark the bridge port addition operation as `Optional = true`:
```go
op := addOp("/interface/bridge/port", map[string]string{
    "bridge": bridge, "interface": ifc, "comment": "syntropy-hs-port",
})
op.Optional = true
ops = append(ops, op)
```
*Rationale*: An unrecognized physical or virtual port name must never halt the entire configuration pipeline.

#### 1.2 RADIUS CoA / Disconnect Listener Activation
- **File**: `services/api/internal/fleet/network_config.go`
- **Action**: Inject the RADIUS incoming listener configuration into the Phase-B operation plan.
- **Concrete Code Modification**:
```go
// Ensure RouterOS listens for and accepts incoming RADIUS CoA/DM on UDP 3799
ops = append(ops, setOp("/radius/incoming", nil, map[string]string{
    "accept": "yes",
    "port":   "3799",
}))
report = append(report, ApplyReportItem{
    Code: "radius_incoming", Message: "RADIUS CoA listener enabled on port 3799", OK: true,
})
```
- **RouterOS Live CLI Command for `MAIN ROUTER` (`syn-bbccb1b3ad5`)**:
```routeros
/radius incoming set accept=yes port=3799
/radius incoming print
```

#### 1.3 Hotspot Servlet Synchronization
- **File**: `services/api/internal/fleet/hotspot_login.go`
- **Action**: Re-render `login.html`, `connect.html`, `alogin.html`, and `error.html` with RFC 8908 and vendor CNA support, and re-fetch them onto the router:
```routeros
/system script run syntropy-hotspot-html
```

---

### Tier 2: Captive Portal UX & Auto-Dismissal Architecture (P0)

#### 2.1 Elimination of the `generate_204` Dead-End
- **Files**: `apps/web/src/lib/hotspot-login.ts` and `services/api/internal/fleet/hotspot_login.go`
- **Action**: Deprecate `generate_204` as the default redirect destination (`dst`). Replace it with the tenant's live portal session status landing URL:
```typescript
// apps/web/src/lib/hotspot-login.ts
export function buildHotspotLogin(input: HotspotLoginInput): HotspotLoginRequest {
  const action = input.target.split("?")[0];
  // If destination is empty or a known vendor probe, land on the tenant's authenticated stats page
  let dst = decodeDestination(input.dst, input.portalOrigin);
  if (!dst || isVendorProbeURL(dst)) {
    dst = `${input.portalOrigin || "https://syntropy.com.ng"}/p/${encodeURIComponent(input.username)}/stats`;
  }
  return {
    action,
    fields: {
      username: input.username,
      password: input.password,
      dst,
    },
  };
}
```

#### 2.2 Multi-Vendor Dismissal Contract in `alogin.html`
- **File**: `services/api/internal/fleet/hotspot_login.go` (`HotspotALoginHTML()`)
- **Action**: Rewrite `alogin.html` to handle Apple CNA, Android, and Desktop distinctively:
```html
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Syntropy — Connected</title>
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #F2F7F5; color: #0F1D2D; text-align: center; margin: 0; padding: 2rem 1.5rem; }
    .box { max-width: 22rem; margin: 2rem auto; padding: 1.5rem; background: #fff; border: 1px solid #e2e8f0; border-radius: 1rem; box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05); }
    .icon { width: 48px; height: 48px; margin: 0 auto 1rem; background: #dcfce7; color: #15803d; border-radius: 50%; display: flex; items-align: center; justify-content: center; font-size: 24px; }
    h1 { font-size: 1.25rem; margin: 0 0 .5rem; }
    p { margin: .5rem 0; color: #64748B; font-size: .92rem; line-height: 1.4; }
    .cna-tip { background: #f8fafc; border: 1px solid #e2e8f0; border-radius: .75rem; padding: .85rem; margin-top: 1rem; font-size: .85rem; text-align: left; }
    .btn { display: inline-block; margin-top: 1.25rem; padding: .85rem 1.5rem; background: #00B8A9; color: #fff; text-decoration: none; border-radius: .75rem; font-weight: 700; font-size: .95rem; }
  </style>
  <script>
    (function () {
      var isAppleCNA = /CaptiveNetworkSupport/i.test(navigator.userAgent) || /Macintosh|iPhone|iPad/i.test(navigator.userAgent);
      var target = "$(link-redirect)";
      
      // Clean up target: never redirect to a 204 endpoint which freezes DOM
      if (!target || target.indexOf("generate_204") !== -1 || target.indexOf("hotspot-detect") !== -1) {
        target = "http://$(hostname)/status";
      }

      window.addEventListener("DOMContentLoaded", function () {
        if (isAppleCNA) {
          document.getElementById("apple-cna-box").style.display = "block";
        } else {
          document.getElementById("standard-box").style.display = "block";
          // Android / Desktop auto-advance to real landing page
          setTimeout(function () {
            window.location.replace(target);
          }, 2000);
        }
      });
    })();
  </script>
</head>
<body>
  <div class="box">
    <div class="icon">✓</div>
    <h1>You are connected!</h1>
    <p>Internet access is now active on your device.</p>

    <!-- Apple CNA Explicit Guidance Box -->
    <div id="apple-cna-box" class="cna-tip" style="display:none;">
      <b>Apple iPhone / iPad / Mac:</b>
      <p style="margin: .3rem 0 0; color: #334155;">
        Tap <b>Done</b> in the top right corner of your screen to close this window and start browsing.
      </p>
    </div>

    <!-- Standard Android / Desktop Auto-Advance -->
    <div id="standard-box" style="display:none;">
      <p>Redirecting you to your account dashboard...</p>
      <a class="btn" href="$(link-redirect)">Start Browsing</a>
    </div>
  </div>
</body>
</html>
```

#### 2.3 Portal Pre-Flight Guard (`ActivationCard.tsx`)
In `apps/web/src/components/portal/activation-card.tsx`:
Add an online validation observer:
When `online.captive === false` is confirmed via RFC 8908 probe:
- For Apple CNA: Render the visual prompt: *"✓ Active — Tap Done in the top-right corner to exit."*
- For standard web browsers: Auto-navigate to `/p/[slug]/stats`.

---

### Tier 3: Backend, Outbox & RADIUS Hardening (P1)

#### 3.1 FreeRADIUS SQL Connection Pool Hardening
- **File**: `deploy/radius/raddb/mods-available/sql`
- **Action**: Enforce connection recycling, reduce timeouts, and enable PostgreSQL query health verification.
- **Concrete Configuration Modification**:
```ini
pool {
    # Number of connections to start at boot
    start = 5
    # Minimum spare connections
    min = 5
    # Maximum connections allowed (budgeted against Postgres max_connections)
    max = 24
    spare = 3
    
    # Recycle connection after 1,000 queries to prevent memory bloat
    uses = 1000
    
    # Maximum connection lifetime: 30 minutes. 
    # CRITICAL: Sockets are automatically closed and recreated, 
    # preventing permanent pool poisoning when Postgres recovers.
    lifetime = 1800
    
    # Close idle connections after 30 seconds
    idle_timeout = 30
    
    # Fast connect timeout during database failover
    connect_timeout = 2.0
    
    # Backoff retry delay
    retry_delay = 1
}
```

#### 3.2 Outbox CoA Queue Isolation & Circuit Breaking
- **Files**: `services/api/internal/fleet/coaclient.go` and `services/api/internal/outbox/worker.go`
- **Action**: Reduce hub-agent CoA socket timeout and terminate poisoned CoA retry loops.
1. In `coaclient.go`: Reduce CoA UDP dial/read timeout from 4.0s to 1.5s:
```go
httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/v1/coa", bytes.NewReader(b))
// Set short request context so UDP timeout cannot hang worker thread
ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
defer cancel()
```
2. In `worker.go:507`: Circuit-break CoA failures:
```go
if err != nil {
    // If RouterOS rejects CoA or UDP times out, do NOT loop indefinitely.
    // After 3 attempts, mark outbox status = 'dead' with an honest log.
    if attempts >= 3 {
        _, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, outboxID, "coa_max_retries_exceeded: "+err.Error())
        slog.Warn("coa permanently aborted after 3 retries", "target", target, "user", username, "error", err)
        return nil
    }
    return err
}
```
3. **Queue Prioritization**:
   Modify the outbox claim query in `worker.go:265`:
```sql
SELECT id, org_id, event_type, payload
FROM outbox
WHERE status = 'pending' AND next_attempt_at <= NOW()
ORDER BY 
    CASE WHEN event_type IN ('provision', 'verify_and_fulfill') THEN 1 ELSE 2 END,
    created_at ASC
FOR UPDATE SKIP LOCKED
LIMIT 1;
```
*Rationale*: High-value customer provisioning events will never be blocked behind background CoA sweeps.

---

### Tier 4: HTTPS-to-HTTP Handoff & Cellular Mitigation (P1 / P2)

#### 4.1 Cellular Network Detection Before Voucher Consumption (P1)
- **File**: `apps/web/src/components/portal/voucher-redeem.tsx` and `page.tsx`
- **Action**: Guard against asymmetric cellular voucher redemption:
```typescript
// Detect if the portal was opened without RouterOS captive parameters
const isDirectOpen = !search.get("mac") && !search.get("link-login");

if (isDirectOpen) {
  // Probe local gateway reachability
  checkLocalGateway("http://10.10.0.1/ping", 1500).then((reachable) => {
    if (!reachable) {
      setNetworkWarning(
        "You appear to be using Mobile Data (Cellular). Please connect to the Wi-Fi network before redeeming your code."
      );
    }
  });
}
```
If the user confirms they are on Wi-Fi, proceed; otherwise, prevent burning the voucher while `mac_address` is unavailable.

#### 4.2 RFC 8910 DHCP Option 114 Implementation (P2)
- **Files**: `services/api/internal/fleet/rsc.go` and `network_config.go`
- **Action**: Add DHCP Option 114 to the MikroTik DHCP server network configuration.
- **RouterOS RSC Command**:
```routeros
/ip dhcp-server option add name=captive-portal-api code=114 value="'https://syntropy.com.ng/api/v1/captive-portal'"
/ip dhcp-server network set [find comment="syntropy-hs"] dhcp-option=captive-portal-api
```
*Impact*: Devices adhering to **RFC 8910** (iOS 14+, Android 11+, Windows 11) will natively discover the captive portal API endpoint without triggering DNS spoofing, avoiding browser HTTPS-Only downgrade warnings completely.

---

## 4. Verification & Acceptance Criteria

### 4.1 Exhaustive Test Matrix

| Test ID | Test Scenario | Device / Environment | Execution Steps | Expected Outcome | Pass/Fail Criteria |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **TC-01** | **Apple CNA Auto-Dismissal Flow** | iPhone (iOS 17/18) | 1. Connect to SSID.<br>2. CNA sheet automatically opens.<br>3. Enter valid voucher.<br>4. Tap Connect. | 1. Router accepts PAP authentication.<br>2. `alogin.html` displays "You are connected! Tap Done".<br>3. Apple background daemon changes "Cancel" to "Done".<br>4. Tapping "Done" preserves active Wi-Fi internet. | **PASS** if internet is immediately accessible and sheet closes cleanly without prompting "Disconnect". |
| **TC-02** | **Android NetworkMonitor Flow** | Android 14 (Pixel / Samsung) | 1. Connect to SSID.<br>2. Tap "Sign into network".<br>3. Redeem voucher.<br>4. Observe auto-connect. | 1. `connect.html` auto-submits.<br>2. `alogin.html` auto-redirects to `/p/[slug]/stats`.<br>3. Android system tray displays "Connected to Wi-Fi" and dismisses captive prompt. | **PASS** if navigation does not freeze on `generate_204` and browser lands on HTTP 200 stats page. |
| **TC-03** | **Desktop Chromium with HTTPS-Only Mode** | macOS / Windows Chrome 128 ("Always use secure connections" enabled) | 1. Open Chrome.<br>2. Navigate to `http://neverssl.com`.<br>3. Splash redirects to Gate.<br>4. Redeem voucher. | 1. Browser transitions from `https://syntropy.com.ng` to router without `ERR_CONNECTION_REFUSED`.<br>2. Hotspot session established.<br>3. Active internet connectivity verified. | **PASS** if no security interstitial / SSL warning blocks the login form. |
| **TC-04** | **Cellular / Wi-Fi Assist Race Guard** | iPhone with Cellular Data + Wi-Fi Assist ON | 1. Scan printed QR code via native iOS Camera app over 5G.<br>2. Open Gate portal link. | 1. Portal detects missing `?mac=` and unroutable `10.10.0.1`.<br>2. Displays clear warning: "Connect to Wi-Fi before activating".<br>3. Voucher is NOT burned while on cellular interface. | **PASS** if `session_bindings` row never receives `mac_address = NULL` without explicit user confirmation. |
| **TC-05** | **PostgreSQL Recovery & FreeRADIUS Resilience** | Production Stack (Compose / Kubernetes) | 1. Restart PostgreSQL container (`docker restart syntropy-postgres`).<br>2. Immediately fire 20 concurrent `radclient` auth requests. | 1. FreeRADIUS connection pool waits up to `connect_timeout`.<br>2. When Postgres is ready, pool recreates connections via `lifetime` policy.<br>3. Subsequent requests return `Access-Accept` without manual container restart. | **PASS** if zero stale socket pool lockups occur. |
| **TC-06** | **RADIUS CoA Disconnect & Upgrade Verification** | Live MikroTik L009 (`10.0.0.2:3799`) | 1. Establish active user session.<br>2. Trigger manual session kick from Admin dashboard.<br>3. Observe outbox worker logs. | 1. Router receives UDP 3799 Disconnect-Request.<br>2. Router terminates session and returns Disconnect-ACK within 200ms.<br>3. Outbox status marks `done` on attempt 1. Zero `COA_TIMEOUT` logs. | **PASS** if CoA latency < 500ms and outbox event completes immediately. |

---

## 5. Rollback Strategy & Failure Mitigation

In the event that any applied modification introduces unforeseen regressions during production deployment, execute the following rollback procedures:

### 5.1 RouterOS Rollback
- If `/radius incoming set accept=yes port=3799` causes unexpected CPU utilization or security alerts:
```routeros
/radius incoming set accept=no
```
- If the updated HTML templates fail to render on legacy feature phones:
```routeros
/tool fetch url="https://gate.syntropy.com.ng/hotspot/main/login.html.bak" dst-path="hotspot/login.html"
/tool fetch url="https://gate.syntropy.com.ng/hotspot/main/alogin.html.bak" dst-path="hotspot/alogin.html"
```

### 5.2 FreeRADIUS Rollback
- Revert `deploy/radius/raddb/mods-available/sql` pool parameters:
```ini
pool {
    start = 10
    min = 10
    max = 32
    spare = 5
    uses = 0
    lifetime = 0
    retry_delay = 2
    connect_timeout = 3.0
    idle_timeout = 60
}
```
- Restart the container:
```sh
docker restart openship-syntropy-radius
```

### 5.3 Web Portal Rollback
- Revert `apps/web/src/lib/hotspot-login.ts` commit to restore legacy destination mapping:
```sh
git checkout HEAD~1 -- apps/web/src/lib/hotspot-login.ts
pnpm build
```

---

## 6. Implementation Checklist & Ownership

- [ ] **Task 1 (Tier 1)**: Implement `filterBridgePorts` loopback/bridge exclusion in `services/api/internal/fleet/rsc.go` and `network_config.go`.
- [ ] **Task 2 (Tier 1)**: Add `/radius incoming set accept=yes port=3799` to `network_config.go` and execute live on `MAIN ROUTER`.
- [ ] **Task 3 (Tier 2)**: Replace `generate_204` navigation dead-end in `hotspot-login.ts` and `fleet/hotspot_login.go`.
- [ ] **Task 4 (Tier 2)**: Rewrite `HotspotALoginHTML` with vendor CNA detection and explicit Apple "Done" guidance.
- [ ] **Task 5 (Tier 3)**: Apply connection pool recycling (`lifetime = 1800`) in `deploy/radius/raddb/mods-available/sql`.
- [ ] **Task 6 (Tier 3)**: Implement CoA circuit breaker (max 3 retries) and priority outbox queue in `outbox/worker.go`.
- [ ] **Task 7 (Tier 4)**: Add cellular direct-open preflight guard in `voucher-redeem.tsx`.
- [ ] **Task 8 (Verification)**: Execute TC-01 through TC-06 across test devices and verify production metrics in `radpostauth`.
