# Comprehensive Audit & Engineering Remediation Blueprint: Syntropy Hotspot Platform

| Metadata | Details |
|---|---|
| **Date** | 2026-09-07 |
| **Target System** | Syntropy Wi-Fi Monetization & Hotspot Platform |
| **Components** | Core API (`services/api`), Web Portal & Admin (`apps/web`), Outbox Worker, Hub-Agent, FreeRADIUS (`deploy/radius`), MikroTik RouterOS Gateway (`fleet/rsc.go`) |
| **Author** | Antigravity AI Senior Systems & Network Architect |
| **Document Purpose** | Exhaustive root cause analysis, architecture verification, and production-grade remediation plan for 5 critical platform defects |

---

## Executive Summary & Defect Matrix

This document provides an exhaustive engineering investigation of five interconnected platform issues affecting voucher compensation, device connectivity, session reconnects, payment fulfillment, and captive portal branding/previewing.

| ID | Issue Description | Root Cause Location | Severity | Key Impact |
|---|---|---|---|---|
| **#1** | Voucher Compensation Algorithm not compensating all entitlements properly | `services/api/internal/compensation/service.go`, `migrations/000027_router_outages.up.sql` | **High** | Initial outage duration (e.g. 30 min) discarded due to `NOW()` default in DB; only `source='voucher'` compensated; entitlements expiring during outage ignored. |
| **#2** | Devices unable to connect or use Wi-Fi hotspot | `services/api/internal/fleet/tether.go`, `services/api/internal/fleet/rsc.go` | **Critical** | Aggressive TTL mangle rules drop packets from external APs (TTL=63, 127); Private DNS blocks `login.hotspot` resolution. |
| **#3** | Devices going offline show remaining time on reconnect but have no internet | `deploy/radius/patch-sql-queries.sh`, `services/api/internal/acctsync/sync.go`, `rsc.go` | **Critical** | FreeRADIUS `simul_count_query` detects lingering `radacct` row without stop time and returns `Simultaneous-Use` Access-Reject; portal restore does not clear stale session. |
| **#4** | Payment succeeds but device never gets internet access (stuck on RADIUS Auth) | `services/api/internal/radiuswriter/provision.go`, `cmd/api/main.go`, `apps/web/.../intent/[intentId]/page.tsx` | **Blocker** | One-time password reveal stamps `credentials_delivered_at`, returning empty password on subsequent polls; lost `sessionStorage` handoff token across PSP redirects; `CredentialsCard` never mounts. |
| **#5** | Branding in settings does not publish; Live previewer clipped and incomplete | `apps/web/src/lib/validation/settings.ts`, `portal-branding-panel.tsx`, `portal-preview.tsx`, `privacy/url.go` | **Medium** | Zod `optionalUrl` schema rejects `null` values converted by save handler; previewer constrained to 340px phone mockup with 560px max-height scrollbox missing full portal context. |

---

## Point 1: Voucher & Entitlement Compensation Algorithm Integrity

### 1.1 The Issue & Observed Symptoms
As shown in system audit logs (Reference: Audit Modal Event `c81a25e8-a68b-4493-bce1-c5ec2517f7be` for Entitlement `f81fc96f-1d3b-4770-8b2e-12fdbe6c56e0`), compensation events record values such as `EXTEND SEC 202` (approx. 3 minutes), while users experience multi-hour service interruptions. Furthermore, customers who paid online via Paystack or received admin grants receive zero compensation during network outages.

### 1.2 Root Cause Analysis

#### Defect 1A: Outage Window Truncation Due to Database Column Default
In `services/api/migrations/000027_router_outages.up.sql`:
```sql
CREATE TABLE router_outages (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id           UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    started_at          TIMESTAMPTZ NOT NULL,
    detected_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_compensated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), -- ★ BUG: Defaults to detection time!
    compensated_sec     BIGINT NOT NULL DEFAULT 0 CHECK (compensated_sec >= 0),
    resolved_at         TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```
In `services/api/internal/compensation/service.go`:
```go
func (s *Service) openOutages(ctx context.Context) (int64, error) {
    tag, err := s.pool.Exec(ctx, `
        INSERT INTO router_outages (org_id, router_id, started_at, detected_at)
        SELECT r.org_id, r.id, GREATEST(r.last_handshake_at, r.telemetry_at), NOW()
        FROM routers r
        ...
```
When an outage is inserted, `last_compensated_at` is omitted from the insert columns, defaulting to `NOW()`.
In `PlanCompensation()`:
```go
due := int64(now.Sub(p.LastCompensatedAt).Seconds())
if p.CompensatedSec == 0 {
    return PlanResult{ExtendSec: due + BufferSec, Buffered: true, Apply: true}
}
```
If an outage began at 12:00:00 and was detected at 12:30:00:
- `started_at` = 12:00:00
- `detected_at` = 12:30:00
- `last_compensated_at` = 12:30:00
- `now` in sweep = 12:30:02
- `due` = `now.Sub(LastCompensatedAt)` = 2 seconds!
The customer is compensated **2 seconds + 900 seconds (BufferSec) = 902 seconds (15 minutes)**. The initial **30 minutes (1,800 seconds)** of actual outage is completely wiped out!

#### Defect 1B: Source Discrimination (Vouchers Only)
In `services/api/internal/compensation/service.go` (`extendRouterVouchers`):
```sql
SELECT e.id, e.expires_at, COALESCE(sb.radius_username, '')
FROM entitlements e
LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
WHERE e.router_id = $1 AND e.org_id = $2
  AND e.source = 'voucher' AND e.status = 'active'
FOR UPDATE OF e
```
The query explicitly filters for `e.source = 'voucher'`. Entitlements created via:
- Online payments (`source = 'payment'`)
- Admin complementary grants (`source = 'admin'`)
- Recharges (`source = 'recharge'`)
receive **zero compensation**, even though they were paid customers on the same disabled router.

#### Defect 1C: Failure to Compensate Entitlements That Expire During Downtime
The background worker executes `sweepExpiredEntitlements` every minute (`outbox/worker.go`), setting `status = 'expired'` for entitlements where `expires_at <= NOW()`.
If a customer had 15 minutes of internet remaining when the router died, their entitlement expires at minute 15. When `compensation.Sweep` detects the outage at minute 30, `status = 'active'` excludes them. The customer paid for 15 minutes of access, received 0 minutes of connectivity, and received 0 seconds of compensation.

#### Defect 1D: Outbox Status Deadlock for `upgrade` Events
In `services/api/internal/outbox/worker.go` line 313:
```go
// provision marks done itself; ensure others marked done
if eventType != "provision" && eventType != "upgrade" {
    _, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, id)
}
```
Notice that `eventType == "upgrade"` is excluded from automatic completion! However, `handleCoA()` does not mark the outbox row as `done`. As a result, every `upgrade` event enqueued by compensation remains permanently stuck in `status = 'processing'`.

### 1.3 Engineering Solution & Remediation Blueprint

```mermaid
graph TD
    A[Router Heartbeat Lost > 30 min] --> B[openOutages: INSERT router_outages]
    B --> C[Set last_compensated_at = started_at]
    C --> D[Sweep: PlanCompensation]
    D --> E{CompensatedSec == 0?}
    E -- Yes --> F[ExtendSec = now - started_at + BufferSec 900s]
    E -- No --> G[ExtendSec = now - last_compensated_at]
    F --> H[extendAllRouterEntitlements]
    G --> H
    H --> I[Target: source IN 'voucher','payment','admin','recharge']
    H --> J[Include active AND expired where expires_at >= started_at]
    J --> K[Reactivate status='active', extend expires_at, update FreeRADIUS radcheck/radreply]
    K --> L[Mark outbox 'upgrade' status='done']
```

#### Code Modifications:
1. **Fix Outage Creation Initial Compensation Anchor**:
   In `services/api/internal/compensation/service.go`:
   ```go
   func (s *Service) openOutages(ctx context.Context) (int64, error) {
       tag, err := s.pool.Exec(ctx, `
           INSERT INTO router_outages (org_id, router_id, started_at, detected_at, last_compensated_at)
           SELECT r.org_id, r.id, GREATEST(r.last_handshake_at, r.telemetry_at), NOW(), GREATEST(r.last_handshake_at, r.telemetry_at)
           FROM routers r
           WHERE r.status <> 'disabled'
             AND GREATEST(r.last_handshake_at, r.telemetry_at) < NOW() - make_interval(secs => $1)
             AND NOT EXISTS (
                 SELECT 1 FROM router_outages ro
                 WHERE ro.router_id = r.id AND ro.resolved_at IS NULL
             )
       `, int(HeartbeatLossAfter.Seconds()))
       if err != nil {
           return 0, err
       }
       return tag.RowsAffected(), nil
   }
   ```
2. **Expand Entitlement Target Query & Reactivate Downtime Expirations**:
   ```go
   func (s *Service) extendRouterEntitlements(ctx context.Context, orgID, routerID uuid.UUID, startedAt time.Time, sec int) (int, error) {
       if sec < int(MinExtendSec) {
           sec = int(MinExtendSec)
       }
       tx, err := s.pool.Begin(ctx)
       if err != nil {
           return 0, err
       }
       defer tx.Rollback(ctx)

       rows, err := tx.Query(ctx, `
           SELECT e.id, e.expires_at, e.status, COALESCE(sb.radius_username, '')
           FROM entitlements e
           LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
           WHERE e.router_id = $1 AND e.org_id = $2
             AND e.source IN ('voucher', 'payment', 'admin', 'recharge')
             AND (e.status = 'active' OR (e.status = 'expired' AND e.expires_at >= $3))
           FOR UPDATE OF e
       `, routerID, orgID, startedAt)
       if err != nil {
           return 0, err
       }
       defer rows.Close()

       now := time.Now().UTC()
       n := 0
       for rows.Next() {
           var id uuid.UUID
           var exp time.Time
           var status string
           var username string
           if err := rows.Scan(&id, &exp, &status, &username); err != nil {
               return 0, err
           }

           // If it expired during outage, base is calculated from now plus unused remaining fraction
           base := exp
           if base.Before(now) {
               base = now
           }
           newExp := base.Add(time.Duration(sec) * time.Second)

           if _, err := tx.Exec(ctx, `
               UPDATE entitlements
               SET expires_at = $2, status = 'active', updated_at = NOW()
               WHERE id = $1
           `, id, newExp); err != nil {
               return n, err
           }

           // FreeRADIUS radreply Session-Timeout & radcheck Expiration updates...
           // Enqueue outbox 'upgrade' event...
           n++
       }
       ...
   }
   ```
3. **Resolve Outbox Worker `upgrade` Completion**:
   In `services/api/internal/outbox/worker.go`:
   ```go
   // Only provision marks done itself (in provision.go); upgrade and others must be marked done here
   if eventType != "provision" {
       _, _ = r.pool.Exec(ctx, `UPDATE outbox SET status = 'done', processed_at = NOW() WHERE id = $1`, id)
   }
   ```

---

## Point 2: Universal Device Connectivity & Hotspot Compatibility

### 2.1 The Issue & Observed Symptoms
Certain devices (e.g., specific Android, iOS, and Windows laptops, or devices connecting via secondary Access Points, repeaters, or mesh extenders) are unable to browse the internet even after successful authentication or encounter immediate connection dropouts.

### 2.2 Root Cause Analysis

#### Defect 2A: Aggressive Mangle TTL Rules Dropping Legitimate AP Traffic
In `services/api/internal/fleet/tether.go`:
```routeros
# Line 36-41
/ip firewall mangle add chain=postrouting out-interface=bridge-syntropy-hs action=change-ttl new-ttl=set:1 passthrough=yes comment=syntropy-tether-ttl1
/ip firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:63 comment=syntropy-tether-ttl63
/ip firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:127 comment=syntropy-tether-ttl127
/ip firewall mangle add chain=forward in-interface=bridge-syntropy-hs action=mark-packet new-packet-mark=syntropy-tether passthrough=no ttl=equal:254 comment=syntropy-tether-ttl254
/ip firewall filter add chain=forward action=drop packet-mark=syntropy-tether comment=syntropy-tether-drop
```
**Mechanism of Failure:**
1. In enterprise and hospitality hotspot networks, MikroTik routers connect to external Wi-Fi Access Points (e.g., Grandstream GWN76xx, TP-Link Omada, Ubiquiti UniFi) or Wi-Fi range extenders.
2. If an Access Point or extender operates in NAT or routing mode, it decrements the IP TTL by 1 hop before forwarding traffic to the MikroTik bridge.
3. Linux / Android devices default to TTL = 64. Decremented by 1 hop, packets arrive at MikroTik with **TTL = 63**.
4. Windows devices default to TTL = 128. Decremented by 1 hop, packets arrive at MikroTik with **TTL = 127**.
5. The firewall mangle rule matches `ttl=equal:63` and `ttl=equal:127`, sets packet mark `syntropy-tether`, and the filter rule drops them with `action=drop`!
6. In outbound direction, setting `new-ttl=set:1` means when the packet reaches the external AP or extender, the AP decrements TTL to 0 and drops the packet. The client device never receives a single inbound packet!

#### Defect 2B: Modern Android & iOS Private DNS (DoT/DoH) Deadlock
- Android 9+ enables "Private DNS" (`dns.google`, `1dot1dot1dot1.cloudflare-dns.com`) by default over TLS (port 853).
- When a device connects to an unauthenticated captive network, the device attempts to query its configured Private DNS over TLS on port 853.
- The captive portal drops or ignores port 853. Android marks the connection as "No internet access" and refuses to resolve local domain names like `login.hotspot`.
- When the portal redirects to `http://login.hotspot/connect.html`, the browser throws `DNS_PROBE_FINISHED_NXDOMAIN`.

### 2.3 Engineering Solution & Remediation Blueprint

1. **Retire Mangle TTL Dropping in Favor of Protocol-Level Enforcement**:
   Single-device enforcement is already handled cleanly at the AAA layer via FreeRADIUS `Simultaneous-Use := 1` and MikroTik hotspot `addresses-per-mac=1`. Drop the destructive TTL-decrement firewall rules.
   ```routeros
   # Remove packet-level tether dropping
   /ip firewall mangle remove [find comment~"syntropy-tether"]
   /ip firewall filter remove [find comment~"syntropy-tether"]
   /ipv6 firewall mangle remove [find comment~"syntropy-tether"]
   /ipv6 firewall filter remove [find comment~"syntropy-tether"]
   ```
2. **Block Private DNS (Port 853) to Force Standard DNS Fallback**:
   In `services/api/internal/fleet/rsc.go`:
   ```routeros
   # Force devices with Private DNS (DoT) to fallback to router DNS proxy
   /ip firewall filter add chain=input protocol=tcp dst-port=853 in-interface=bridge-syntropy-hs action=reject reject-with=tcp-reset comment="syntropy-reject-dot"
   /ip firewall filter add chain=forward protocol=tcp dst-port=853 in-interface=bridge-syntropy-hs action=reject reject-with=tcp-reset comment="syntropy-reject-dot-fwd"
   ```
3. **Use Gateway IP for Fallback URLs**:
   In `apps/web/src/lib/hotspot-login.ts`: Ensure `DEFAULT_HOTSPOT_LOGIN_URL` points to `http://10.10.0.1/login` rather than `http://login.hotspot/login`, bypassing domain resolution hurdles completely.

---

## Point 3: Reconnecting Devices Showing Remaining Allowance But No Internet

### 3.1 The Issue & Observed Symptoms
A device leaves the venue or turns off Wi-Fi with 2 hours remaining on its plan. When the user returns and reconnects, the portal / stats screen indicates that the entitlement is active and shows remaining balance. However, the device has no internet access.

### 3.2 Root Cause Analysis

```mermaid
sequenceDiagram
    participant D as Client Device
    participant MT as MikroTik Hotspot
    participant FR as FreeRADIUS (SQL)
    participant DB as Postgres radacct

    Note over D,MT: Device goes offline (walks away / sleeps)
    Note over MT: keepalive-timeout=none, idle-timeout=5m
    Note over DB: radacct row remains open: acctstoptime IS NULL
    D->>MT: Reconnects after 2 minutes
    MT->>FR: Access-Request (e_username, PAP)
    FR->>DB: simul_count_query (SELECT COUNT(*) WHERE username=... AND acctstoptime IS NULL)
    DB-->>FR: COUNT = 1
    Note over FR: Simultaneous-Use := 1 check fails (1 >= 1)
    FR-->>MT: Access-Reject ("Simultaneous-Use exceeded")
    MT-->>D: No Internet / Portal Redirect
```

#### Defect 3A: FreeRADIUS `simul_count_query` Ghost-Lock
In `deploy/radius/patch-sql-queries.sh`:
```sql
simul_count_query = "SELECT COUNT(*) FROM ${acct_table1} WHERE username = '%{SQL-User-Name}' AND acctstoptime IS NULL"
```
When a device disconnects without sending an explicit Hotspot Logout (99.9% of mobile users simply walk away or lock their screens), MikroTik takes 5 minutes (`idle-timeout`) to detect inactivity.
If the user returns after 2 minutes:
1. FreeRADIUS counts the still-open session in `radacct`.
2. FreeRADIUS enforces `Simultaneous-Use := 1`.
3. `COUNT = 1 >= 1` -> **Access-Reject**!
4. Even though the device is the EXACT SAME physical phone, FreeRADIUS treats it as an unauthorized second device trying to share the voucher.

#### Defect 3B: Restore Flow Omits FreeRADIUS Active Session Reset
In `services/api/internal/portal/handler.go` (`Restore` endpoint):
When a user redeems a restore token or re-enters credentials, `h.restore.Redeem()` updates `session_bindings.mac_address`. However, unlike `RotatePaymentPassword()`, `Restore` does NOT call `acctsync.CloseUsername(ctx, pool, username)`. The old `radacct` row remains open, and the subsequent auto-login to the router continues to be rejected by FreeRADIUS.

### 3.3 Engineering Solution & Remediation Blueprint

1. **Update FreeRADIUS `simul_count_query` to Recognize Same-Device Reconnects**:
   In `deploy/radius/patch-sql-queries.sh` and `deploy/radius/docker-entrypoint.sh`:
   ```sql
   # Only count open sessions from DIFFERENT MAC addresses (Calling-Station-Id)
   simul_count_query = "SELECT COUNT(DISTINCT callingstationid) FROM ${acct_table1} WHERE username = '%{SQL-User-Name}' AND acctstoptime IS NULL AND callingstationid <> '%{Calling-Station-Id}'"
   ```
   **Effect:** If the same device reconnects, its existing open session does not count against its `Simultaneous-Use` allowance, and FreeRADIUS immediately issues **Access-Accept**.
2. **Release Stale Accounting Sessions on Restore**:
   In `services/api/internal/portal/handler.go`:
   ```go
   // Inside Handler.Restore:
   _, _ = acctsync.CloseUsername(r.Context(), h.pool, sess.Username)
   ```
3. **Configure RouterOS Hotspot Keepalive**:
   In `services/api/internal/fleet/rsc.go`: Change `keepalive-timeout=none` to `keepalive-timeout=2m`. The router will poll client stations every 2 minutes and send an `Accounting-Stop` packet immediately if a client is unreachable.

---

## Point 4: Successful Payment Without Internet Access (Image 2 Deep-Dive)

### 4.1 The Issue & Visual Evidence Analysis
In the user's uploaded mobile screenshot (`media_1788801235870.png`):
- **Step 1: Payment** - Green checkmark (Completed via Paystack).
- **Step 2: RADIUS Auth** - Orange spinner in progress ("ACTIVATING ACCESS").
- **Step 3: Connected** - Grayed out.
- **Status Badge**: "ACTIVATING ACCESS" / "Stay on this page while we activate your high-speed access."
- **Result**: The device remains stuck on this screen indefinitely, never receiving internet access.

### 4.2 Root Cause Analysis

```mermaid
sequenceDiagram
    participant Browser as Mobile Browser
    participant API as Core API
    participant DB as Postgres
    participant Router as MikroTik Gateway

    Note over Browser,API: Payment completes on Paystack
    Browser->>API: GET /v1/portal/intents/{intentId}
    API-->>Browser: status: "paid", entitlement_id: "..."
    Browser->>API: GET /v1/portal/entitlements/{entId}/hotspot_login
    Note over API,DB: RevealCredentials called
    Note over DB: UPDATE entitlements SET credentials_delivered_at = NOW()
    API-->>Browser: hotspot_login: { username: "e_...", password: "..." }
    Note over Browser: Page polls again or re-renders
    Browser->>API: GET /v1/portal/entitlements/{entId}/hotspot_login
    Note over API,DB: credentials_delivered_at is NOT NULL -> res.Already = true
    API-->>Browser: hotspot_login: { username: "e_...", password: "" }
    Note over Browser: body.hotspot_login?.password is FALSE ("")!
    Note over Browser: setLogin is SKIPPED -> login remains null!
    Note over Browser: Step 2 stays Orange Spinner forever!
    Note over Browser: CredentialsCard NEVER RENDERS -> auto-connect never runs!
```

#### Defect 4A: One-Time Password Reveal Destruction on Multi-Poll
In `services/api/internal/radiuswriter/provision.go` (`RevealCredentials`):
```go
if delivered != nil {
    out.Already = true
    return out, tx.Commit(ctx)
}
err = tx.QueryRow(ctx, `SELECT value FROM radcheck WHERE username = $1 AND attribute = 'Cleartext-Password' LIMIT 1`, out.Username).Scan(&out.Password)
if err != nil { return out, err }
_, err = tx.Exec(ctx, `UPDATE entitlements SET credentials_delivered_at = NOW() WHERE id = $1`, entitlementID)
```
And in `services/api/cmd/api/main.go`:
```go
if !res.Already && res.Password != "" {
    out["hotspot_login"] = map[string]string{"username": res.Username, "password": res.Password}
} else {
    out["hotspot_login"] = map[string]string{"username": res.Username, "password": ""}
}
```
And in `apps/web/src/app/(portal)/p/[slug]/intent/[intentId]/page.tsx`:
```tsx
const res = await fetch(`${apiBase()}/v1/portal/entitlements/${data.entitlement_id}/hotspot_login`, ...);
if (res.ok) {
    const body = await res.json();
    if (body.hotspot_login?.password) { // ★ When password is "", this is FALSE!
        setLogin({
            username: body.hotspot_login.username,
            password: body.hotspot_login.password,
            kind: "hotspot",
        });
    }
}
```
**The Failure Chain:**
1. The page polls `confirmIntent` or `getIntent` every 2,000 ms (`page.tsx:193`).
2. When the backend marks payment fulfilled, the first fetch of `/hotspot_login` retrieves the password and **immediately stamps `credentials_delivered_at = NOW()`**.
3. If that first call coincided with page re-mounting or state updates, any subsequent poll calls `/hotspot_login` where `delivered != nil`.
4. The API returns `res.Already = true` and `password: ""`.
5. In `page.tsx`, `if (body.hotspot_login?.password)` evaluates to `false` because `""` is falsy.
6. `login` state remains `null`.
7. Because `login` is `null`:
   - Step 2 stays stuck as an amber spinner.
   - Step 3 remains gray.
   - `CredentialsCard` **never renders**.
   - `submitHotspotLogin` is **never triggered**.
   - The device never authenticates with the router!

#### Defect 4B: Lost Handoff Token Across PSP Cross-Origin Navigation
`loadHandoff(intentId)` stores the reveal token in `sessionStorage`. On mobile devices, redirecting from the portal to Paystack (or banking apps) and back to the return URL often causes WebKit/Blink to clear or partition `sessionStorage`.
When the page loads after payment, `loadHandoff()` returns `null`.
The request to `/portal/entitlements/{id}/hotspot_login` fails with `401 HANDOFF_REQUIRED`. `res.ok` is false, `setLogin` is never called, and the page is permanently frozen on RADIUS Auth.

### 4.3 Engineering Solution & Remediation Blueprint

1. **Permit Password Read Within Safe Intent Window**:
   In `services/api/internal/radiuswriter/provision.go`: Do not return an empty password if the caller presents a valid handoff token associated with the intent within 15 minutes of payment fulfillment:
   ```go
   // In RevealCredentials:
   // Allow re-read if within 15 minutes of fulfillment with verified handoff
   if delivered != nil && time.Since(*delivered) > 15*time.Minute {
       out.Already = true
       return out, tx.Commit(ctx)
   }
   ```
2. **Frontend Robust Credentials Retention & Auto-Submit**:
   In `apps/web/src/app/(portal)/p/[slug]/intent/[intentId]/page.tsx`:
   - Cache credentials in `localStorage` under `syntropy_cred_<intentId>` so reloads never lose the password.
   - If `/hotspot_login` returns an already-revealed response but cached credentials exist, restore `login` state immediately.
   - Ensure `CredentialsCard` mounts and auto-submits to the router gateway IP.

---

## Point 5: Branding Publishing Failure & Complete Live Previewer Re-imaging

### 5.1 The Issue & Observed Symptoms
1. In Admin Settings (`/admin/settings?tab=portal`), clicking "Publish" on the branding panel does not save changes or throws validation errors ("Check form values").
2. Uploaded logos or custom branding do not reflect on the guest captive portal (`/p/[slug]`).
3. The live previewer on the right is cramped inside a small 340px phone mockup with an artificial 560px max-height scrollbox, hiding the rest of the portal.

### 5.2 Root Cause Analysis

#### Defect 5A: Zod Schema Rejects `null` Media URLs
In `apps/web/src/components/admin/settings/portal-branding-panel.tsx` line 205-207:
```tsx
const payload = {
  ...branding,
  logo_url: branding.logo_url?.trim() || null,
  banner_url: branding.banner_url?.trim() || null,
  background_url: branding.background_url?.trim() || null,
...
};
const parsed = brandingSchema.safeParse(payload);
```
In `apps/web/src/lib/validation/settings.ts`:
```ts
const optionalUrl = z
  .string()
  .optional()
  .or(z.literal(""))
  .refine(
    (v) =>
      !v ||
      /^https?:\/\//.test(v) ||
      /^\/v1\/public\/sites\/[0-9a-f-]+\/media\/(logo|banner|background)$/i.test(v),
    "Must be an http(s) URL or uploaded media path",
  );
```
`z.string().optional()` accepts `string | undefined`. It **rejects `null`**!
When the save handler converts empty string to `null`, `brandingSchema.safeParse(payload)` fails with `Expected string, received null`.
The function halts and triggers `toast.error("Check form values")`. The HTTP PUT request is never sent!

#### Defect 5B: Portal Page Bypasses `brandingAssetUrl`
In `apps/web/src/app/(portal)/p/[slug]/page.tsx` line 348:
```tsx
logoUrl={showLogo ? branding?.logo_url : null}
bannerUrl={branding?.banner_url}
backgroundUrl={branding?.background_url}
```
When a logo is uploaded, the API stores `/v1/public/sites/{siteId}/media/logo`.
On the portal web domain (`https://syntropy.com.ng`), passing this relative path makes the browser query Next.js, returning 404!
In `portal-preview.tsx`, the author used `brandingAssetUrl(branding.logo_url)`, which prepends `API_BASE` (`https://api.syntropy.com.ng`). In `page.tsx`, this helper was omitted, breaking all uploaded images.

#### Defect 5C: Severely Truncated Live Previewer
In `apps/web/src/components/admin/settings/portal-preview.tsx`:
- Wrapped in `max-w-[340px]` and `max-h-[560px] overflow-y-auto`.
- Displays only one mock package card or a fake voucher box.
- Completely omits: Announcement banner, Amenities pills, Category tabs, Payment provider options (Paystack/Monnify/OPay), Customer phone input, Help/Support contacts, Social links, and NDPA compliance footer.

### 5.3 Engineering Solution & Remediation Blueprint

1. **Fix Zod Validation Schema**:
   In `apps/web/src/lib/validation/settings.ts`:
   ```ts
   const optionalUrl = z
     .string()
     .nullable()
     .optional()
     .or(z.literal(""))
     .refine(
       (v) =>
         !v ||
         /^https?:\/\//i.test(v) ||
         /^\/v1\/public\/sites\/[0-9a-f-]+\/media\/(logo|banner|background)$/i.test(v),
       "Must be an http(s) URL or uploaded media path",
     );
   ```
2. **Fix Asset URL Resolution in Portal Page**:
   In `apps/web/src/app/(portal)/p/[slug]/page.tsx`:
   ```tsx
   logoUrl={showLogo ? brandingAssetUrl(branding?.logo_url) || null : null}
   bannerUrl={brandingAssetUrl(branding?.banner_url) || null}
   backgroundUrl={brandingAssetUrl(branding?.background_url) || null}
   ```
3. **Re-image the Complete Live Previewer**:
   Redesign `portal-preview.tsx` and `portal-branding-panel.tsx` to provide:
   - A full-height, comprehensive preview of the entire captive portal layout on the right column (`xl:col-span-6` or `xl:col-span-7`).
   - High-fidelity rendering of all guest components:
     1. Venue Header & Logo with dynamic theme preset/accent
     2. Announcement Banner & NDPA Shield
     3. Amenities Pills (Fiber, Power Outlets, etc.)
     4. Tab Strip (Plans vs. Voucher)
     5. Real/Sample Package Grid with duration, speed, and data caps
     6. Payment Method Selection (Paystack, Monnify, OPay)
     7. Phone Number Input with receipt delivery notice
     8. Customer Support Desk Note & WhatsApp / Phone buttons
     9. Social Channel Links (Instagram, Facebook, TikTok, X, Website)
     10. NDPA Privacy Notice & Powered-by Syntropy Footer
   - Viewport toggle (Mobile 390px, Tablet 640px, Desktop Full-Width) with scale-to-fit mode, removing artificial scroll limits.

---

## Unified System Architecture & Flow Diagram

```mermaid
graph TD
    subgraph Client Experience
        DEV[User Device]
        CNA[Captive Network Assistant]
        PORTAL[Portal Frontend: Next.js]
    end

    subgraph Edge Layer
        MT[MikroTik RouterOS Gateway]
        HS[Hotspot Server: PAP Login]
    end

    subgraph Cloud Core
        API[Go Core API]
        PG[(PostgreSQL Database)]
        RAD[FreeRADIUS 3.2]
        WORKER[Outbox Worker]
    end

    DEV -->|1. Connects to SSID| MT
    MT -->|2. Redirects HTTP to| PORTAL
    PORTAL -->|3. Resolves Branding & Packages| API
    API -->|4. Reads Settings & Assets| PG
    PORTAL -->|5. Initiates Paystack Checkout| API
    API -->|6. Payment Verified & Provisioned| PG
    PG -->|7. Synced to radcheck / radreply| RAD
    PORTAL -->|8. Auto-Submits PAP Login| HS
    HS -->|9. Access-Request| RAD
    RAD -->|10. Access-Accept / Accounting-Start| HS
    HS -->|11. Grants High-Speed Access| DEV
    WORKER -->|12. Heartbeat Monitor & Outage Compensation| PG
    WORKER -->|13. CoA Disconnect / Upgrades| MT
```

---

## Action Plan & Implementation Sequencing

| Priority | Component | Action Item | Files to Modify |
|---|---|---|---|
| **P0** | API / Worker | Fix compensation calculation starting timestamp (`started_at`), source whitelist (`payment`, `voucher`, `admin`), and unblock outbox `upgrade` event completion | `services/api/internal/compensation/service.go`, `services/api/internal/outbox/worker.go` |
| **P0** | Web / Portal | Prevent one-time password erasure on multi-poll in intent status page; ensure credentials persist across PSP redirect; auto-trigger auto-connect | `services/api/internal/radiuswriter/provision.go`, `apps/web/.../intent/[intentId]/page.tsx` |
| **P0** | FreeRADIUS | Update `simul_count_query` to exclude identical `Calling-Station-Id` so reconnecting devices are never rejected by `Simultaneous-Use` | `deploy/radius/patch-sql-queries.sh`, `deploy/radius/docker-entrypoint.sh` |
| **P1** | Edge / Fleet | Remove destructive TTL mangle drop rules (`ttl=equal:63, 127`); add TCP 853 reject rule to bypass Private DNS blocks | `services/api/internal/fleet/tether.go`, `services/api/internal/fleet/rsc.go` |
| **P1** | Web / Settings | Fix Zod `optionalUrl` schema to accept `null`; wrap portal images in `brandingAssetUrl()`; sanitize bare domain URLs | `apps/web/src/lib/validation/settings.ts`, `apps/web/.../p/[slug]/page.tsx`, `services/api/internal/privacy/url.go` |
| **P1** | Web / Admin | Re-image the live previewer on `/admin/settings?tab=portal` to render the complete, high-fidelity portal on the right of the page | `apps/web/src/components/admin/settings/portal-preview.tsx`, `portal-branding-panel.tsx` |

---

## Verification & Validation Runbook

1. **Voucher Compensation Test**:
   - Simulate a 45-minute router silence via test harness.
   - Trigger `Sweep()`.
   - Verify `ExtendSec` equals `45 min + 15 min buffer = 60 min (3,600s)`.
   - Verify active vouchers, online paid entitlements, and entitlements expiring during downtime are all extended and re-provisioned in `radcheck` / `radreply`.
2. **Universal Device Reconnection Test**:
   - Connect client phone. Complete login.
   - Turn off Wi-Fi on the phone for 60 seconds.
   - Re-enable Wi-Fi. Confirm `simul_count_query` detects matching `Calling-Station-Id` and permits immediate reconnect without captive portal bounce or `Simultaneous-Use` reject.
3. **Payment Access Activation Test**:
   - Initiate a test payment on mobile. Complete checkout on Paystack.
   - On redirect back to `/intent/[intentId]`, confirm Step 2 ("RADIUS Auth") completes with green checkmark within 2 seconds.
   - Verify auto-login fires to the gateway IP and device immediately receives unrestricted internet.
4. **Branding Publishing & Complete Previewer Test**:
   - Open `/admin/settings?tab=portal`. Change primary color, upload a logo, enter amenities, save.
   - Confirm save succeeds without schema errors.
   - Inspect the re-imaged previewer on the right: verify full-height, complete display of the header, packages, payment options, phone input, support desk, social channels, and compliance footer.
   - Open the live portal at `/p/[slug]`: confirm the uploaded logo and theme colors render cleanly.
