# Ops Runbook Skeleton — Syntropy

| Field | Value |
| :--- | :--- |
| **Document type** | Operations Runbook (skeleton — fill-in ready) |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Status** | Draft skeleton for ops readiness |
| **Date** | 2026-08-03 |
| **Related** | Deployment `docs/ops/2026-08-03-syntropy-deployment.md`; HLD Appendix A bootstrap; PRD CJ-4/CJ-5 |

**How to use:** Replace every `[FILL]` with environment-specific values. Keep this runbook free of live secrets — store secrets in the vault named in each procedure.

**On-call severity legend**

| Sev | Meaning |
| :--- | :--- |
| **SEV-1** | Payments or AAA down for many sites |
| **SEV-2** | Single-org or single-router major impact |
| **SEV-3** | Degraded / workaround exists |
| **SEV-4** | Cosmetic / backlog |

---

## 0. Global contacts & systems

| Item | Value |
| :--- | :--- |
| Primary on-call | `[FILL: pager/rotation URL]` |
| Network/AAA specialist | `[FILL]` |
| Vault / KMS console | `[FILL]` |
| Grafana / metrics | `[FILL: dashboard URL]` |
| Staging admin | `[FILL: https://app.staging…]` |
| Prod admin | `https://app.syntropy.io` |
| Paystack dashboard | `[FILL: org or platform ops access model]` |
| Lab jump host | `[FILL]` |

---

## 1. Router onboard checklist

**Goal:** New MikroTik appears online (WG handshake) and passes test RADIUS auth (CJ-4).  
**Refs:** FR-FLT-01…04; HLD Appendix A; `POST /v1/routers/{id}/bootstrap`.

### 1.1 Preconditions

- [ ] Org exists; operator role `owner` or `admin`
- [ ] Site created
- [ ] Package(s) active (for later portal test)
- [ ] Paystack keys saved if payment test required
- [ ] Lab/prod RADIUS and WG hub reachable from NAS uplink

### 1.2 Admin console steps

1. Create **Site** → name/location `[FILL]`.  
2. Create **Router** under site:
   - `enforcement_mode`: `radius` (default) or `socket` (Phase 4 micro)
   - Note generated `nas_identifier` (e.g. `nf-…`)  
3. **Bootstrap** router → download/copy:
   - `.rsc` script  
   - one-time secrets: WG private key, RADIUS secret, API user/pass (if shown)  
4. Confirm UI: `bootstrap_secrets_delivered_at` set; secrets not re-displayed.

### 1.3 On the MikroTik

1. Console/Winbox access local.  
2. Import `.rsc` (or paste blocks):
   - WireGuard interface + peer (hub endpoint, **PersistentKeepalive=25**)  
   - RADIUS client → `radius.syntropy.io` (or env host), secret, **nas-id**  
   - `/radius incoming` enabled; accept from hub WG IP  
   - Hotspot profile RADIUS login; walled garden domains  
   - Portal redirect with identity query params  
   - Firewall: WG allow; RADIUS outbound; CoA from hub; **block public 8728**  
3. Reboot or enable interfaces as script requires.  
4. Verify WG: peer handshake non-zero.

### 1.4 Cloud verification

| Check | How | Pass |
| :--- | :--- | :--- |
| Peer online | Admin fleet status / hub-agent `GET /internal/v1/peers` | `last_handshake_at` recent (&lt; 2 min) |
| NAS inventory | FR/SQL `nas` or app router row | `nas_identifier` matches |
| Test auth | §2 RADIUS test auth | Access-Accept |
| Portal | `wifi…/…?router=slug` | Packages list |

### 1.5 Failure matrix

| Symptom | Likely cause | Action |
| :--- | :--- | :--- |
| No handshake | UDP 51820 blocked; wrong hub key/endpoint | Check ISP firewall; re-bootstrap peer |
| Handshake OK, auth fail | RADIUS secret mismatch; wrong radius host | Re-check secret dual-store; FR clients |
| Auth OK, no captive | Walled garden miss | Add wifi/api/paystack domains |
| CoA fail later | Incoming RADIUS not enabled | Fix `/radius incoming` + filter |

### 1.6 Record

| Field | Value |
| :--- | :--- |
| Org / site / router IDs | `[FILL]` |
| nas_identifier | `[FILL]` |
| wg_allowed_ip | `[FILL]` |
| Date / operator | `[FILL]` |

---

## 2. RADIUS test auth procedure

**Goal:** Prove IF-NAS-RADIUS Access-Request → Accept with expected attributes without full customer payment.

### 2.1 Tools

- `radtest` / `radclient` on jump host  
- Or Hotspot login form with known `e_<uuid>` after lab provision  
- FreeRADIUS debug (lab only): `freeradius -X` **never long-running on prod**

### 2.2 Create lab entitlement (preferred)

1. Use staging admin **or** API to create paid/test provision for a package on target router.  
2. Obtain `radius_username` = `e_<entitlement_uuid>` and password via controlled lab endpoint / one-time hotspot_login.  
3. Note `nas_identifier` of target router.

### 2.3 radtest (example shape)

```bash
# [FILL] host, secret, username, password
radtest '<e_uuid>' '<password>' radius.syntropy.io:1812 0 '<org_or_lab_radius_secret>'
```

For NAS-Identifier testing, use `radclient` with attribute file:

```text
User-Name = e_...
User-Password = ...
NAS-Identifier = nf-...
Calling-Station-Id = AA-BB-CC-DD-EE-FF
```

### 2.4 Expected Access-Accept attributes (Hotspot)

| Attribute | Expectation |
| :--- | :--- |
| `Session-Timeout` | Remaining seconds &gt; 0 |
| `Mikrotik-Rate-Limit` | Matches package snapshot |
| `Acct-Interim-Interval` | `120` (default) |
| Recv/Xmit limits | If package has data_bytes |
| Simultaneous-Use | From package `shared_users` |

### 2.5 Hotspot form path

1. Associate SSID; land on portal.  
2. After provision, portal `GET .../hotspot_login` → POST to NAS `/login`.  
3. Client online; FR `radacct` Start appears within interim window.

### 2.6 Failure matrix

| Result | Action |
| :--- | :--- |
| Reject / timeout | Secret, FR down, unknown NAS-Identifier, user missing in radcheck |
| Accept wrong attrs | radiuswriter bug / wrong package snapshot |
| Accept but no traffic | Hotspot profile / IP pool / firewall on NAS |

### 2.7 Cleanup

- [ ] Revoke lab entitlement  
- [ ] Confirm radcheck removed / reject  
- [ ] Optional DM if session hung  

---

## 3. Tunnel down playbook

**Severity:** SEV-2 per site; SEV-1 if hub-wide.  
**SLI:** Stale handshake alert **&lt; 2 minutes** after loss (PRD).  
**Impact:** CoA/DM and socket/API mgmt fail; **new Auth/Acct still work** if FR public path up (hybrid AAA). Existing sessions continue until Session-Timeout.

### 3.1 Detect

| Signal | Source |
| :--- | :--- |
| Alert `tunnel_stale` | C-WRK tunnel health / Telegram (FR-FLT-05) |
| `last_handshake_at` old | hub-agent peers list / admin UI |
| Customer: “can’t upgrade/revoke mid-session” | Support |

### 3.2 Triage

1. Scope: one router vs all peers.  
2. Check hub host: WG process up, UDP 51820 open, CPU/net.  
3. Check hub-agent mTLS from API.  
4. Check NAS: power, uplink, WG peer config.  
5. Check ISP CGNAT change / blocked UDP.

### 3.3 Mitigate

| Scope | Action |
| :--- | :--- |
| Single NAS | Power cycle; re-import WG section; verify keepalive 25s |
| Hub | Restart WG carefully; verify all handshakes; page network if mass outage |
| Prolonged | Rely on Session-Timeout for enforcement; queue CoA outbox retries; avoid dual writers |

### 3.4 Verify recovery

- [ ] Handshake fresh  
- [ ] Optional: force test CoA or revoke lab user  
- [ ] Clear alert; note time-to-detect and time-to-recover  

### 3.5 Escalate

| If | Then |
| :--- | :--- |
| Hub disk/key loss | SEV-1; restore hub key from vault; mass re-bootstrap risk |
| FR also down | SEV-1 payments→access closed for new auths |

### 3.6 Postmortem fields

| Field | Value |
| :--- | :--- |
| Start / detect / recover | `[FILL]` |
| Root cause | `[FILL]` |
| Customer impact | `[FILL]` |
| Follow-up ticket | `[FILL]` |

---

## 4. Payment stuck / late fulfill

**Severity:** SEV-2 (single user) → SEV-1 (many intents `fulfillment_pending`).  
**Refs:** FR-PAY-04, FR-PAY-08, FR-PAY-09; late fulfill window **paid_at + 7d**.

### 4.1 Symptoms

- Paystack success; portal spins; user not online  
- Intent `paid` / `fulfillment_pending` not `fulfilled`  
- Outbox `provision` pending/dead  

### 4.2 Immediate checks

| Check | Query / place | Pass |
| :--- | :--- | :--- |
| Webhook received | Logs by `reference` / `intent_id` | HMAC 200 path |
| Payment row | DB payments unique on paystack id | Exists once |
| Outbox | `provision` state | pending/processing/done/dead |
| Worker health | metrics / process | Running |
| RADIUS rows | radcheck for `e_*` | Present if done |
| PG locks / errors | worker logs | No deadlock storm |

### 4.3 Paystack verify (support)

1. Admin **manual verify** (FR-PAY-09): `GET` Paystack verify by reference via API.  
2. If paid at Paystack but no local payment: **safe reprocess** (§7) after HMAC-valid path.  
3. Never manually INSERT payment without idempotency keys.

### 4.4 Unstick provision

| Outbox state | Action |
| :--- | :--- |
| `pending` long | Check worker; claim stuck `processing` past TTL → requeue |
| `dead` | Inspect error (FR SQL, KMS, hub); fix cause; requeue once |
| done but no online | hotspot_login / NAS login failure — user instruction; regenerate credentials if policy allows |
| paid, no outbox | Bug — create provision event in TX only via supported admin repair tool `[FILL: tool name]` |

### 4.5 Late fulfill

- Within 7 days of pay: re-run provision path is allowed.  
- After late window: product policy `[FILL: refund vs extend]` — default escalate product.

### 4.6 Comms

- SMS fail must **not** block fulfill (NFR-REL-05); retry `send_sms` only.  
- Tell user: payment OK; restoring access; restore token if MAC changed.

### 4.7 Closeout

- [ ] Intent `fulfilled`; user Access-Accept  
- [ ] No double entitlement  
- [ ] Timeline in ticket  

---

## 5. Grace abuse investigation

**Severity:** SEV-3 usually; SEV-2 if unpaid grace rate breaches **&lt; 0.5%** SLI.  
**Refs:** FR-PAY-06/07; rate limits HLD §9.1.4; three clocks.

### 5.1 Indicators

| Metric / log | Suspicion |
| :--- | :--- |
| High grace grants / low paid conversion | Abuse or bank delay |
| Same MAC/IP/phone many grants | Limit evasion |
| grace_expired without revoke | Sweeper failure — **SEV-2** |

### 5.2 Investigation steps

1. Pull grace grants for org last 24h: MAC, IP, phone, intent id, outcomes.  
2. Compare to `grace_policy` JSON (defaults: 3/MAC/h, 5/IP/h, 10/phone/day, 300s grace).  
3. Check rate-limit 429s vs bypass bugs.  
4. Confirm sweeper revokes RADIUS on grace expiry.  
5. Check bank-transfer webhook lag (NIBSS) before accusing user.

### 5.3 Containment

| Action | Who |
| :--- | :--- |
| Tighten org `grace_policy` (shorter duration, lower caps) | Owner/admin or support with approval |
| Disable grace `enabled: false` | Org policy |
| Revoke active grace entitlements | Admin revoke + CoA |
| Block abusive MAC/phone at portal | Feature `[FILL: if implemented]` |

### 5.4 Evidence pack

| Item | Value |
| :--- | :--- |
| Org id | `[FILL]` |
| Time range | `[FILL]` |
| Sample intent ids | `[FILL]` |
| Unpaid grace % | `[FILL]` |
| Action taken | `[FILL]` |

---

## 6. Secret rotation

**General:** Rotate one class at a time; verify health between steps. Record in audit log (FR-AUTH-05).

### 6.A Paystack (per org BYOK)

| Step | Action |
| :--- | :--- |
| 1 | Operator generates new secret in Paystack dashboard (test or live as appropriate) |
| 2 | Admin UI: `PUT` Paystack credentials (secret never re-displayed) |
| 3 | Update Paystack webhook URL if pathToken rotated — `[FILL: whether pathToken rotates with secret]` |
| 4 | Send test webhook / small test charge |
| 5 | Confirm HMAC success; old secret discarded by operator |
| 6 | Audit: who/when |

**Failure:** 401 on webhooks → verify pathToken + new secret; temporary dual-accept not supported unless engineered.

### 6.B RADIUS secret (org-scoped)

| Step | Action |
| :--- | :--- |
| 1 | Generate new secret in app (rotation API or re-bootstrap flow) |
| 2 | Update envelope ciphertext in app SoR |
| 3 | Materialize FreeRADIUS catch-all / operational store for org |
| 4 | Re-bootstrap **all** org routers; import new `.rsc` / RADIUS secret |
| 5 | radtest with new secret; reject old |
| 6 | Monitor auth fail spike during rollout |

**Risk:** Mid-rollout mixed secrets → auth failures on non-updated NAS. Schedule maintenance window per org.

### 6.C JWT signing key (platform)

| Step | Action |
| :--- | :--- |
| 1 | Introduce new key id (`kid`) with dual-verify if supported; or short maintenance |
| 2 | Deploy API with new `SYNTROPY_JWT_SIGNING_KEY` / key ring |
| 3 | Invalidate users re-login if single-key cutover |
| 4 | Invalidate old refresh tokens if applicable |
| 5 | Confirm admin/agent login |

**Never** commit keys; store in `[FILL: secrets manager path]`.

### 6.D Related secrets (quick)

| Secret | Rotation note |
| :--- | :--- |
| Hub-agent mTLS | Issue new client certs; roll API/worker; revoke old |
| WG hub key | High impact — re-peer all routers |
| Termii / Telegram | Org credentials API; test SMS/alert |
| KMS CMK | Cloud re-wrap procedure; never delete old CMK early |
| RouterOS API pass | Re-bootstrap socket routers |

---

## 7. Webhook replay — safe reprocess

**Goal:** Recover missed `charge.success` (or refund/dispute) without double-grant or double-SMS storms.  
**Refs:** FR-PAY-03/04; NFR-REL-02; IF-PAYSTACK-WH; TC-PAY-IDEM-*.

### 7.1 Principles

1. Prefer **Paystack-signed** body replay (same raw bytes + valid HMAC).  
2. Handler must be **idempotent** on `paystack_transaction_id` / reference.  
3. Do not “fix” money state with ad-hoc SQL.  
4. Heavy work stays on **outbox**; ACK stays fast.

### 7.2 When to reprocess

| Situation | OK to replay? |
| :--- | :--- |
| Webhook never hit (downtime) | Yes — from Paystack logs |
| 500 after valid sig (commit fail) | Yes — Paystack retries or manual |
| 401 HMAC fail | **No** until secret/path fixed |
| Already fulfilled | Yes — must no-op safely |
| Unknown event type | Replay OK; log-only 200 |

### 7.3 Procedure (manual safe)

1. Identify `org_id`, `pathToken`, Paystack `reference` / transaction id.  
2. Fetch event payload from Paystack dashboard/API.  
3. On secure jump host:

```bash
# Pseudocode — use internal tool when available
# BODY=raw json file; SECRET=tenant secret from vault decrypt one-shot
# SIG=HMAC_SHA512(BODY, SECRET)
curl -X POST "https://api.syntropy.io/v1/webhooks/paystack/${PATH_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "x-paystack-signature: ${SIG}" \
  --data-binary @body.json
```

4. Expect **200**.  
5. Verify: one payment row; intent progressed; single outbox provision/upgrade.  
6. If payment exists and outbox dead: fix worker and **requeue outbox**, do not re-insert payment.

### 7.4 Refund / dispute replay

| Event | Expected |
| :--- | :--- |
| Refund success | intent/payment `refunded`; outbox `revoke` + `coa_disconnect`; idempotent if already revoked |
| Dispute | `disputed` + revoke path; Telegram alert |

### 7.5 Forbidden

- [ ] Replaying with platform secret on wrong org pathToken  
- [ ] Editing amount in body  
- [ ] Disabling HMAC “temporarily” in prod  
- [ ] Double manual top-up of agent wallet to “compensate” without ledger  

### 7.6 Record

| Field | Value |
| :--- | :--- |
| reference / txn id | `[FILL]` |
| HTTP result | `[FILL]` |
| Before/after intent status | `[FILL]` |
| Operator | `[FILL]` |

---

## 8. Quick reference — severity & first actions

| Incident | Sev | First 5 minutes |
| :--- | :--- | :--- |
| API 5xx mass | SEV-1 | Check deploy; rollback image; PG |
| Webhooks 401 mass | SEV-1 | Secret/path regression; not FR |
| FR down | SEV-1 | New auths fail; restart FR; sessions hold |
| Single tunnel down | SEV-2 | §3 |
| Stuck payment | SEV-2 | §4 |
| Grace sweeper fail | SEV-2 | Revoke runaway grace; fix sweeper |
| SMS delay only | SEV-3 | Fulfill OK; retry comms |

---

## 9. Related documents

| Doc | Path |
| :--- | :--- |
| Deployment | `docs/ops/2026-08-03-syntropy-deployment.md` |
| Test strategy | `docs/test/2026-08-03-syntropy-test-strategy.md` |
| HLD / bootstrap | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` |
| PRD | `docs/prd/2026-08-03-syntropy-prd.md` |

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial fill-in skeleton for ops procedures |

---

*End of Ops Runbook Skeleton — Syntropy v1.0.0*
