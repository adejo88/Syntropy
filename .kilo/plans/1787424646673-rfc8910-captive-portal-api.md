# RFC 8910 Captive Portal API & RFC 8908 captive+json Endpoint Implementation Plan

## Goal
Add native OS captive portal detection support (RFC 8910/8908) to Syntropy by:
1. Serving an `application/captive-portal+json` state endpoint at `GET /v1/captive/{routerSlug}`
2. Advertising the endpoint via DHCP Option 114 in the MikroTik bootstrap script
3. Keeping the legacy `login.html` hijack path intact as fallback

## Architecture Constraints (verified in codebase)

| Constraint | Impact |
|------------|--------|
| API runs on remote VPS; client traffic NAT'd by MikroTik | Cannot identify device by source IP; must use explicit `?mac=` query param |
| Bootstrap script generated per router in `internal/fleet/rsc.go` | Option 114 URL built from `portalFQDN` + `p.PortalSlug` |
| Legacy flow uses `dns-name` static A record + replaced `login.html` | Must NOT remove/weaken existing walled garden or redirect logic |
| Entitlement state: `expires_at`, `bytes_used`, `bytes_limit` in `entitlements` table | `seconds-remaining` and `bytes-remaining` are trivially derivable |
| Session binding: `session_bindings.mac_address` → entitlement | MAC lookup path for authenticated state |

## Implementation Tasks

### 1. RFC 8908 Endpoint — `GET /v1/captive/{routerSlug}`

**Files to create/modify:**
- `services/api/internal/portal/captive.go` — new handler (follows `portal/handler.go` patterns)
- `services/api/cmd/api/main.go` — route registration near line 195
- `apps/web/src/lib/api.ts` — `fetchCaptiveState(slug, mac?)` client function
- `apps/web/src/lib/validation/captive.ts` — zod schema for response

**Handler logic (`captive.go`):**
```go
type CaptiveResponse struct {
    Captive            bool   `json:"captive"`
    UserPortalURL      string `json:"user-portal-url,omitempty"`
    CanExtendSession   bool   `json:"can-extend-session,omitempty"`
    SecondsRemaining   *int64 `json:"seconds-remaining,omitempty"`
    BytesRemaining     *int64 `json:"bytes-remaining,omitempty"`
}
```

**State resolution:**
1. Parse `routerSlug` from path; lookup router via `fleet.ResolveRouterBySlug` (returns orgID, siteID)
2. Parse optional `?mac=` query param; normalize to lowercase `aa:bb:cc:dd:ee:ff`
3. If `mac` present:
   - Query `session_bindings` JOIN `entitlements` for this router's org
   - Check: status ∈ {active, grace} AND `expires_at > NOW()` AND (`bytes_limit` IS NULL OR `bytes_used < bytes_limit`)
   - If valid: `captive: false`, compute `seconds_remaining = expires_at - NOW()`, `bytes_remaining = bytes_limit - bytes_used` (omit if NULL), `can-extend-session: true`
   - If invalid/expired: fall through to captive=true
4. If no `mac` or not found:
   - `captive: true`
   - `user-portal-url: https://{portalFQDN}/p/{routerSlug}` (from router's `HotspotLoginBaseURL` or derived)
   - `can-extend-session`: `packages.Service.ListActiveForOrg(orgID)` returns non-empty
   - Omit remaining fields

**Standards compliance:**
- Response header: `Content-Type: application/captive-portal+json; charset=utf-8`
- Header: `Cache-Control: no-store`
- ETag: SHA-256 of `{entitlementID}:{expiresAt}:{bytesUsed}` when authenticated; random UUID when captive
- On `If-None-Match` match → `304 Not Modified` (no body)
- Malformed MAC → 400 `PORTAL_INVALID_REQUEST`
- Unknown slug → 404 `PORTAL_NOT_FOUND`
- Rate limit: reuse `rateLimiter` from `portal/handler.go` (60 req/min per IP)

### 2. DHCP Option 114 in Bootstrap Generator

**File:** `services/api/internal/fleet/rsc.go`

**Location:** After hotspot DHCP network add (~line 318), before bridge port config.

**Generated script block:**
```routeros
/ip dhcp-server option remove [find comment=syntropy-capport]
/ip dhcp-server option add name=syn-capport code=114 value="'https://<portalFQDN>/v1/captive/<portalSlug>'" comment=syntropy-capport
:do { /ip dhcp-server network set [find comment=syntropy-hs] dhcp-option-114=syn-capport } on-error={}
```

**Implementation details:**
- Use same `scheme` logic as Gate URL block (line 536-543): https for domains, http for bare IPs
- Only generate when `portalFQDN != "" && portalFQDN != "localhost"`
- Idempotent remove-before-add matching existing script style
- Comment: `# RFC 8910 §4.1 DHCPv4 Option 114 (Captive Portal API URL). DHCPv6 Option 103 for IPv6 — not generated (no DHCPv6 on hotspot bridge today)`

### 3. Portal Hand-off (MAC → API)

**Files:**
- `apps/web/src/app/(portal)/p/[slug]/page.tsx` — read `mac` from URL query (already captured)
- `apps/web/src/lib/api.ts` — add `fetchCaptiveState(slug, mac?)`
- `apps/web/src/lib/validation/captive.ts` — zod schema for CaptiveResponse

**Behavior:**
- On portal load, if `mac` query param present, call `fetchCaptiveState(slug, mac)`
- If response `captive: false`, render banner: "You have X min / Y MB remaining"
- Purely display — never gate redeem/buy flows on this call

### 4. Documentation & Tests

**OpenAPI:**
- Update `docs/api/openapi-v1.yaml` and `services/api/openapi/openapi-v1.yaml`
- New path `/v1/captive/{routerSlug}` with `get`, `application/captive-portal+json` response

**HLD:**
- Add section to `docs/design/2026-08-03-syntropy-hld-interface-spec.md` noting RFC 8910/8908 support

**Go tests (`internal/portal/captive_test.go`):**
| Case | Expected |
|------|----------|
| Unknown router slug | 404 PORTAL_NOT_FOUND |
| No MAC param | 200, captive=true, user-portal-url, can-extend-session |
| MAC not in session_bindings | 200, captive=true, user-portal-url |
| MAC with active entitlement | 200, captive=false, seconds-remaining, bytes-remaining (if capped), can-extend-session=true |
| MAC with expired/revoked entitlement | 200, captive=true, no remaining fields |
| MAC with quota exhausted | 200, captive=true, no remaining fields |
| Valid ETag → If-None-Match | 304 Not Modified |
| Malformed MAC | 400 PORTAL_INVALID_REQUEST |

**RSC test (`internal/fleet/rsc_test.go`):**
- Assert generated script contains option-114 lines with correct URL when portalFQDN set
- Assert option-114 absent when portalFQDN is empty/localhost

**Web tests (`apps/web/src/lib/captive.test.ts`):**
- Mock fetch → assert field mapping, 64-bit integer handling for `bytes-remaining`

## Dependencies & Order

1. **Endpoint handler** (captive.go) — depends on `fleet.Service`, `packages.Service`, `session_bindings` table
2. **Route registration** — trivial once handler exists
3. **Bootstrap generator change** — independent, can be done in parallel
4. **Portal client + UI** — depends on endpoint being live
5. **Tests** — after implementation; use existing test patterns

## Risks & Mitigations

| Risk | Mitigation |
|------|------------|
| MAC normalization mismatch between RouterOS (`XXX-XXX`) and Postgres (`XX:XX:XX:XX:XX:XX`) | Use same normalization as `session_bindings.mac_address::macaddr` accepts; test both formats |
| ETag collisions if entitlement reused | Include `bytes_used` in hash; changes on every accounting update |
| Legacy devices still hit login.html → cert warnings | Acceptable — RFC 8910 is additive; cert warnings only affect old CNA paths |
| Walled garden must allow API FQDN pre-auth | Verify `allowedHotspotLogin`/`hotspotLoginFallback` already permit the Gate FQDN (they do) |

## Validation Plan

1. Unit tests pass: `go test ./internal/portal/... ./internal/fleet/...`
2. Integration: `make compose-up && curl -i http://localhost/v1/captive/test-slug`
3. Manual: iOS/Android join SSID → native captive UI opens without cert warnings
4. RouterOS verification: `/ip dhcp-server network print detail` shows `dhcp-option-114=syn-capport`
5. `make ci` (or repo-equivalent) green

## Open Questions (resolved in prompt)

1. **Identification method** → `?mac=` query param (prompt decision: opt-in, not IP-based)
2. **Additive vs cutover** → Additive (prompt decision: keep login.html path)
3. **DHCPv6 Option 103** → Out of scope (no DHCPv6 on hotspot bridge)
4. **Media type** → `application/captive-portal+json` (RFC 8908), NOT `application/captive+json`

## Files Summary

| File | Action |
|------|--------|
| `services/api/internal/portal/captive.go` | Create |
| `services/api/cmd/api/main.go` | Modify (add route) |
| `services/api/internal/fleet/rsc.go` | Modify (Option 114 block) |
| `apps/web/src/lib/api.ts` | Modify (add fetchCaptiveState) |
| `apps/web/src/lib/validation/captive.ts` | Create |
| `apps/web/src/app/(portal)/p/[slug]/page.tsx` | Modify (call fetchCaptiveState) |
| `docs/api/openapi-v1.yaml` | Modify |
| `services/api/openapi/openapi-v1.yaml` | Modify |
| `docs/design/2026-08-03-syntropy-hld-interface-spec.md` | Modify |
| `services/api/internal/portal/captive_test.go` | Create |
| `services/api/internal/fleet/rsc_test.go` | Modify (assertions) |
| `apps/web/src/lib/captive.test.ts` | Create |