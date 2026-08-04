# Security Design & Lightweight Threat Model

# Syntropy — Nigerian WiFi & WISP Monetization Platform

| Field | Value |
| :--- | :--- |
| **Document type** | Security Design / Lightweight Threat Model |
| **Product** | **Syntropy** |
| **Version** | `1.0.0` |
| **Status** | Draft for implementation & security review |
| **Date** | 2026-08-03 |
| **Author** | Engineering / Security |
| **SDLC position** | Companion to HLD; gates every phase PR |
| **Primary requirements** | `docs/prd/2026-08-03-syntropy-prd.md` (NFR-SEC-*) |
| **Architecture** | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` |
| **LLD modules** | `docs/design/lld/2026-08-03-syntropy-lld-critical-modules.md` |
| **Hosts** | `api.syntropy.io` · `gate.syntropy.io` · `app.syntropy.io` · `radius.syntropy.io` |

**Purpose:** Give implementers a **concrete** security design: assets, trust boundaries, STRIDE-style threats per major interface, AuthN/AuthZ matrix, secret handling, portal abuse controls, NDPR/privacy defaults, secure defaults for SaaS vs self-host, per-phase checklists, and incident response notes (key rotation, secret leak).

This is a **lightweight** threat model suitable for Phase 0–4 delivery — not a full formal risk assessment. Severity is product-relative (money leakage and free-bandwidth fraud are top priority).

---

## 1. Document control

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial security design for Syntropy |

**Related KD:** redesign KD-2 BYOK, KD-5 outbox, KD-6 three clocks, KD-9 KMS envelope, KD-10 atomic wallet; HLD KD-HLD-1 façade, KD-HLD-14 hybrid AAA, KD-HLD-15 hotspot handoff.

---

## 2. Security objectives

| ID | Objective | Success signal |
| :--- | :--- | :--- |
| SO-1 | **Zero monetary leakage** | No double-grant, double-debit, or forged webhook fulfill |
| SO-2 | **No free permanent access** | Unpaid grace &lt; policy; abuse rate KPI &lt; 0.5% |
| SO-3 | **Secrets never in UI/Next.js** | CI + review: no `sk_*`, no DB write URLs in `apps/web` |
| SO-4 | **Tenant isolation** | Org A JWT cannot read/write org B resources |
| SO-5 | **Least privilege** | RBAC in Go middleware only (NFR-SEC-05) |
| SO-6 | **NDPR-aware PII** | Minimize; documented retention; no card PANs |
| SO-7 | **Survivable ops** | Key rotation &amp; secret-leak runbooks exist before GA |

**Out of scope for this doc:** Physical NAS theft, ISP legal intercept, full SOC2 evidence pack (future).

---

## 3. Assets

### 3.1 Critical assets (C)

| Asset | Why critical | Location |
| :--- | :--- | :--- |
| **Tenant Paystack secret keys** | Forge charges/webhooks; drain merchant | PG ciphertext + KMS; memory during use |
| **Webhook path tokens** | Narrows webhook target surface | PG `paystack_credentials.webhook_path_token` |
| **Org RADIUS packet-auth secret** | Spoof Access-Request / CoA | App envelope + FR operational plaintext |
| **RouterOS API passwords** | Full NAS control | Envelope in PG; socket mode |
| **WireGuard private keys (NAS)** | Tunnel impersonation | One-time bootstrap only; on NAS after import |
| **Hub-agent mTLS client certs** | CoA/peer control plane | API/worker filesystem / secret store |
| **Member/agent JWT signing keys** | Auth bypass | KMS/env; not in DB |
| **Agent wallet balances** | Real NGN value at risk | PG `agents.wallet_balance_kobo` + ledger |
| **Payment &amp; entitlement integrity** | Free internet / double sell | PG intents, payments, entitlements, outbox |
| **Voucher codes (plaintext at issue)** | Cash-equivalent access | Memory/print once; hash at rest |
| **Hotspot PAP passwords** | Session hijack until timeout | radcheck; once-only portal reveal |
| **Comms tokens** (Termii/WA/TG) | Spam / social eng | Envelope in PG |

### 3.2 Sensitive assets (H)

| Asset | Notes |
| :--- | :--- |
| End-user phone, email, MAC | Restore + receipts; NDPR PII |
| `raw_event` Paystack JSON | May contain PII; restrict admin access |
| Audit logs | Tamper-evident append-only preferred |
| `session_bindings` / radacct | Location/session metadata |
| Bootstrap `.rsc` | Contains secrets at generation time |

### 3.3 Availability assets (M)

| Asset | Notes |
| :--- | :--- |
| FreeRADIUS 1812/1813 | New logins fail closed if down |
| Go API + PG | Checkout and admin stop |
| WireGuard hub | CoA/mgmt fail; **existing** sessions keep local Session-Timeout |
| Next.js portal | UX only; cannot mint money alone |

---

## 4. Trust boundaries (align HLD §7.2)

```
                    Internet untrusted
                           │
         ┌─────────────────┼─────────────────┐
         │ TB-1 Public web │ TB-2 Webhook    │
         │ wifi/app/api    │ Paystack → api  │
         └────────┬────────┴────────┬────────┘
                  │                 │
                  ▼                 ▼
            ┌──────────────────────────┐
            │  C-API / C-WEB edge      │
            └────────────┬─────────────┘
                         │ TB-3 Data
                         ▼
                  ┌──────────────┐
                  │ C-PG / C-WRK │
                  └──────┬───────┘
         ┌───────────────┼───────────────┐
         │ TB-4 AAA      │ TB-5 CoA      │ TB-6 WG
         │ Auth/Acct UDP │ hub→NAS WG    │ NAS↔hub
         ▼               ▼               ▼
    FreeRADIUS      hub-agent        MikroTik
         │
         │ TB-7 Secrets (KMS + FR nas.secret exception)
         ▼
       C-KMS
```

| ID | Boundary | Inside | Outside | Primary controls |
| :--- | :--- | :--- | :--- | :--- |
| **TB-1** | Public web | C-WEB, C-API public routes | Browsers, bots | TLS 1.2+, CORS, rate limits, JWT Bearer |
| **TB-2** | Webhook | C-API webhook handlers | Paystack | Path token + HMAC-SHA512 tenant secret |
| **TB-3** | Data plane | C-PG | App/workers only | Private net; no Next.js DB; DB roles |
| **TB-4** | AAA Auth/Acct | C-FR public UDP | NAS fleets | Shared secret; NAS-Identifier; rate limits |
| **TB-5** | AAA CoA | Hub-agent → NAS over WG | — | WG keys; NAS accept CoA only from hub WG IP |
| **TB-6** | Mgmt tunnel | C-HUB ↔ C-NAS | Internet path of WG | Peer-per-router; AllowedIPs /32 |
| **TB-7** | Secrets | KMS + ciphertext; FR operational secret | Operators (masked UI) | Envelope; ACL; rotation |

**Hard rules:**

1. Next.js is **outside** TB-3 and TB-7 for secrets.  
2. CoA never crosses public Internet to NAS.  
3. User **data plane** internet does not transit Syntropy cloud.

---

## 5. STRIDE-style threats by major interface

Severity: **C** critical · **H** high · **M** medium · **L** low.

### 5.1 IF-WEB-API — Next.js ↔ Go API (`api.syntropy.io`)

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **S** Spoofing | Stolen admin JWT | H | Short access TTL (15m); HTTPS only; XSS CSP on `app`/`wifi`; no long-lived token in localStorage preferred |
| **S** | Portal pretends another router/org | H | Resolve `routerSlug` → org **server-side**; never trust body `org_id` |
| **T** Tampering | Client-supplied `amount_kobo` | C | Amount from package snapshot only |
| **T** | Replay money POST | H | `Idempotency-Key`; unique constraints |
| **R** Repudiation | Admin wallet top-up denied later | M | `audit_logs` for credential, top-up, revoke, regenerate-credentials |
| **I** Info disclosure | Error messages leak other orgs | M | Prefer 404 over 403 for cross-tenant resource IDs |
| **I** | JWT in logs | H | Structured logs redact `Authorization` |
| **D** DoS | Intent/redeem flood | M | Rate limits §6 portal; edge WAF optional SaaS |
| **E** Elevation | Viewer calls PUT paystack | C | `RequireRoles` middleware; tests per role |

**CSRF:** Phase 1 Bearer-from-SPA → CSRF N/A. If cookies later: `SameSite` + double-submit CSRF (HLD).

### 5.2 IF-PAYSTACK-WH — Paystack → Go API

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **S** | Forged `charge.success` | C | HMAC-SHA512 with **tenant** secret; constant-time compare; pathToken |
| **S** | Path token brute force | H | High-entropy token (32+ bytes); 404 on miss; rate limit webhook IP if needed |
| **T** | Body tamper after sign | C | Verify over **raw** body before JSON parse |
| **T** | Replay old success | H | Unique `paystack_transaction_id`; idempotent insert |
| **T** | Amount underpay fulfill | C | Compare event amount to `intent.amount_kobo`; mismatch → no provision + alert |
| **R** | Dispute over charge | M | Store `raw_event`; payment ledger immutable |
| **I** | Webhook error returns secret hints | L | Generic 401/404 bodies |
| **D** | Slow handler exhausts workers | H | ACK-fast; outbox only; body size cap (~1 MiB) |
| **E** | Webhook grants cross-org access | C | Credential load by pathToken binds org; intent must match org_id |

### 5.3 IF-NAS-RADIUS — MikroTik → FreeRADIUS (public UDP 1812/1813)

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **S** | Attacker spoofs NAS with stolen secret | H | Strong org secret (32+); rotation; optional future IP allowlists; reject unknown NAS-Identifier |
| **S** | Shared CGNAT secret across tenants (misconfig) | C | **Forbidden** in multi-tenant prod without isolation controls; lab flag only |
| **T** | Auth attribute injection | M | FreeRADIUS SQL only; no unlang eval of untrusted UI strings into replies from portal |
| **I** | Username enumeration | L | Usernames are UUIDs (`e_<uuid>`); low value |
| **D** | UDP flood Auth | H | FR `limit`; host firewall; metrics; capacity plan |
| **E** | Guess Hotspot password | H | 16+ char random alphabet; Simultaneous-Use; short grace timeout |
| **E** | Use expired entitlement | M | Session-Timeout absolute; sweeper revoke; radcheck delete |

**Offline resilience:** Local Session-Timeout on NAS is intentional (availability); not a bypass of paid expiry if timeout was set correctly at Access-Accept.

### 5.4 IF-WG-NAS / IF-WRK-COA — WireGuard + CoA

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **S** | Rogue peer with stolen WG private key | H | One-time private key delivery; re-bootstrap rotates; hub AllowedIPs /32 |
| **S** | CoA from internet to NAS :1700 | C | NAS firewall: CoA only from hub WG IP; no public 1700 |
| **T** | Malicious CoA attrs from compromised API | H | Only C-WRK builds CoA; hub-agent mTLS; no public CoA API |
| **I** | Secret in CoA HTTP body logged | H | Worker/hub **must not** log `secret` field |
| **D** | WG flapping | M | Keepalive 25s; CoA retry via outbox; Auth/Acct still public |
| **E** | Hub-agent open without mTLS | C | mTLS required; private network; no public bind |

### 5.5 IF-BROWSER-PORTAL / portal abuse

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **S** | Fake portal phishing | H | Operators train users on `gate.syntropy.io`; TLS cert; HSTS on portal host |
| **T** | MAC spoof to steal grace | M | Rate limits per MAC **and** IP **and** phone; short grace; grace only after intent |
| **T** | Voucher code guessing | H | High entropy codes; hash at rest; redeem rate limit; lock on redeem TX |
| **I** | hotspot_login password XSS theft | H | CSP; password once; prefer immediate NAS POST; avoid logging |
| **D** | Package list scrape | L | Short cache; rate limit |
| **E** | Grace without payment intent | C | **KD-7:** grace only after PaymentIntent created |

### 5.6 IF-API-KMS / IF-API-PG (secrets & data)

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **I** | DB dump of Paystack secrets | C | Envelope encryption; DEK wrap; CMK in KMS/Vault |
| **I** | FR `nas.secret` plaintext dump | H | Restricted DB role; disk encryption; rotation runbook |
| **T** | SQL injection | C | Parameterized queries (pgx); no string concat SQL |
| **E** | Next.js with DB URL | C | Architecture ban; deploy secrets only on API/worker |
| **D** | Connection exhaustion | M | PgBouncer; pool limits |

### 5.7 Agent wallet / vouchers (domain)

| STRIDE | Threat | Sev | Mitigation |
| :--- | :--- | :--- | :--- |
| **T** | Concurrent overdraft | C | `UPDATE … WHERE balance >= amount`; CHECK ≥ 0 |
| **T** | Double batch on retry | H | Idempotency-Key unique per org |
| **I** | Full voucher codes in list API | H | List returns hints only; plaintext only at issue |
| **E** | Agent calls admin top-up | C | Agent JWT `typ=agent`; separate routes |

---

## 6. AuthN / AuthZ matrix by role

### 6.1 Principals

| Principal | AuthN | Token claims | Host surface |
| :--- | :--- | :--- | :--- |
| **Anonymous portal user** | None (rate-limited) | — | `gate.syntropy.io` → portal APIs |
| **Member owner** | email/password → JWT | `typ=member`, `role=owner`, `org_id` | `app.syntropy.io` |
| **Member admin** | same | `role=admin` | `app.*` |
| **Member cashier** | same | `role=cashier` | `app.*` |
| **Member viewer** | same | `role=viewer` | `app.*` |
| **Agent** | phone/PIN → JWT | `typ=agent`, `agent_id`, `org_id` | `app.*` agent routes |
| **Paystack** | pathToken + HMAC | — | `api.*` webhook |
| **Telegram** | pathToken + bound chat_id | — | `api.*` TG webhook |
| **Worker** | not public | DB + mTLS to hub | private |
| **Hub-agent** | mTLS from API net | — | private |

### 6.2 Authorization matrix (normative)

Legend: **F** full · **R** read · **W** write/create · **—** deny · **Own** self/agent scope only.

| Capability | owner | admin | cashier | viewer | agent | portal |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| Org profile patch | F | F | — | R | — | — |
| Members CRUD | F | F | — | R | — | — |
| Paystack / comms credentials | F | F | — | — | — | — |
| Sites / routers CRUD | F | F | — | R | — | — |
| Router bootstrap | F | F | — | — | — | — |
| Packages CRUD | F | F | R | R | — | — |
| Portal packages list | — | — | — | — | — | R |
| Create PaymentIntent | — | — | — | — | — | W |
| Grace / redeem / restore / handoff | — | — | — | — | — | W* |
| Payments list | F | F | R | R | — | Own intent |
| Manual pay verify | F | F | — | — | — | — |
| Entitlement revoke/extend | F | F | — | — | — | — |
| Regenerate credentials | F | F | — | — | — | — |
| Agent CRUD | F | F | — | R | — | — |
| Wallet top-up | F | F | — | — | — | — |
| Issue voucher batch | F | F | W† | — | Own | — |
| Void voucher | F | F | — | — | — | — |
| Expenses CRUD | F | F | W† | R | — | — |
| Reports P&amp;L | F | F | R† | R | — | — |
| Audit logs | F | F | — | — | — | — |

\* Portal mutations rate-limited; no admin power.  
† Optional org policy; default cashier may issue vouchers if product enables; default expenses write = admin+.

**Enforcement rules:**

1. All checks in **Go middleware + handler ownership** — UI hide is not security.  
2. `org_id` from JWT must equal resource `org_id` (except super-admin platform ops — none in Phase 1).  
3. Agent cannot use member routes even with stolen path knowledge (`typ` check).  
4. Portal cannot pass `Authorization` member JWT to elevate — portal routes ignore member role for privilege (public handlers only).

### 6.3 Password & token policy

| Item | Default |
| :--- | :--- |
| Member password | min 10 chars; argon2id; breach check optional P2 |
| Agent PIN | min 6 digits + lockout after N fails |
| Access JWT TTL | 15 minutes |
| Refresh TTL | 7 days (if enabled); rotation on use |
| Portal handoff | single reveal; no long-lived password API |
| Login rate limit | 20 / IP / min |

---

## 7. Secret handling

### 7.1 Classification & storage

| Secret | Storage | Access | UI |
| :--- | :--- | :--- | :--- |
| Paystack **secret** | Envelope (ciphertext + wrapped DEK) | C-API payments/webhooks decrypt in memory | Write-only; never re-display |
| Paystack **public** | Plaintext OK | Portal checkout | Display |
| Webhook path token | High entropy; unique | Ingress routing | Show once at create / rotate |
| RADIUS org secret | Envelope in app; **plaintext operational** for FR | fleet/radiuswriter materialize | Bootstrap one-time |
| RouterOS API pass | Envelope | Socket worker | Bootstrap one-time |
| WG private (NAS) | **Not stored** after bootstrap | NAS only | One-time `secrets_one_time` |
| WG public | Plaintext | Hub peer mgmt | Display |
| Termii / WA / TG tokens | Envelope | Comms worker | Write-only |
| JWT signing key | Env / KMS | Auth package | Never API response |
| Hub mTLS | Files / secret manager | API + worker | Ops only |
| Voucher codes | **Hash** at rest (SHA-256+pepper or argon) | Redeem compare | Full code only at issue/print |
| Hotspot PAP password | radcheck Cleartext-Password | Handoff once | Once-only portal |

### 7.2 KMS envelope (normative)

```
Encrypt: DEK random → AES-256-GCM(plaintext, AAD=org_id||purpose) → Wrap DEK with CMK
Decrypt: Unwrap DEK → Open → use → zeroize
```

- **SaaS:** Cloud KMS CMK per environment (staging/prod); optional per-tenant CMK later.  
- **Self-host:** `SYNTROPY_MASTER_KEY` 32-byte + documented rotation; Vault Transit adapter preferred if available.  
- KMS outage → **fail closed** on decrypt paths (503), not plaintext fallback.

### 7.3 Bootstrap one-time secrets

1. `POST /v1/routers/{id}/bootstrap` returns `secrets_one_time` **once**.  
2. Set `bootstrap_secrets_delivered_at`.  
3. Subsequent calls require `?rotate=true` (new keys) or return public fields only.  
4. TLS only; admin role required; audit log.  
5. Warn operator: treat `.rsc` download as a password file.

### 7.4 RADIUS dual-store residual risk

Operational FreeRADIUS needs a usable secret (catch-all client under CGNAT). Residual risk of FR config/SQL dump is **accepted with controls**:

- Disk encryption on FR/PG volumes  
- DB role `syntropy_radius` cannot read app credential tables  
- App role cannot be used by FreeRADIUS process  
- Rotation runbook (§11)  
- Prefer Auth-over-WG hard mode for high-security tenants (HLD-OQ-7, not Phase 1 default)

### 7.5 Logging & memory

- Never log: Paystack secret, RADIUS secret, PAP password, voucher full code, WG private, Authorization header, CoA `secret` field.  
- Allow: `org_id`, `intent_id`, `reference` (paystack ref OK), last4 voucher hint, nas_identifier.  
- Zeroize decrypted secrets after request/handler scope where practical (Go byte slice overwrite helper).

---

## 8. Portal abuse & grace fraud

### 8.1 Threat narrative

Attacker on SSID repeatedly starts bank-transfer intents and consumes **grace** for free bandwidth, or guesses vouchers, or floods Paystack init.

### 8.2 Controls (defaults — HLD §9.1.4)

| Limit key | Default | Purpose |
| :--- | :--- | :--- |
| `portal.intent_create_per_ip_per_min` | 10 | Checkout flood |
| `portal.intent_create_per_mac_per_hour` | 20 | Device spam |
| `portal.grace_grants_per_mac_per_hour` | 3 | Free-bandwidth fraud |
| `portal.grace_grants_per_ip_per_hour` | 5 | Shared NAT still bounded |
| `portal.grace_grants_per_phone_per_day` | 10 | Identity recycle |
| `portal.redeem_attempts_per_ip_per_min` | 10 | Voucher brute force |
| `portal.restore_attempts_per_ip_per_min` | 10 | Token brute force |
| Grace duration | 300s | Short window |
| Grace only after intent | required | KD-7 |
| `grace_consumed` flag | once per intent | No multi-grace same intent |

### 8.3 Grace fraud detection (ops)

| Signal | Action |
| :--- | :--- |
| Grace grants / paid conversion &lt; threshold | Alert owner; tighten `grace_policy` |
| Many grace from one MAC across intents | Auto-disable grace for org temporarily (flag) |
| Intent create spike | 429 + edge rate limit |

### 8.4 Captive portal content security

- CSP: default-src self; connect-src `api.syntropy.io` `https://api.paystack.co` Paystack CDN as required; frame-src Paystack.  
- No inline secrets.  
- Walled garden must include Paystack + API or checkout fails (availability / support risk, not direct money theft).

---

## 9. NDPR / privacy

Nigeria Data Protection Regulation (NDPR) alignment for implementable defaults — not legal advice.

### 9.1 PII fields inventory

| Field | Purpose | Lawful basis (product) | Sensitivity |
| :--- | :--- | :--- | :--- |
| Phone (E.164) | Receipt SMS, restore OTP | Contract / legitimate interest access restore | H |
| Email | Paystack checkout / receipt | Contract | M |
| MAC address | Session binding, rate limit | Legitimate interest network ops | M |
| Client IP | Rate limit, fraud | Legitimate interest | M |
| Name (member/agent) | Admin UX | Contract | M |
| Paystack raw_event | Dispute support | Legitimate interest / legal | H |
| RADIUS acct (bytes, session times) | Cap enforcement, support | Legitimate interest | M |

**Never stored:** Card PAN, CVV, full bank password — Paystack hosts checkout.

### 9.2 Retention defaults (SaaS)

| Data class | Default retention | Notes |
| :--- | :--- | :--- |
| Payment + intent rows | **7 years** or org lifetime | Financial dispute |
| Entitlements / session_bindings | **90 days** after expiry | Then anonymize MAC/phone optional |
| radacct | **30–90 days** | Rolling; enough for bytes_used |
| notification_logs | **90 days** | |
| audit_logs | **2 years** | |
| outbox done | **30 days** | |
| Support export/delete org | **P1 process** | Soft-delete org + purge job (PRD OQ-5) |

Self-host: operator sets retention; document knobs in compose env.

### 9.3 Data minimization rules

1. Portal: phone optional unless SMS restore required by org policy.  
2. MAC stored when provided; not used as primary identity.  
3. Admin lists mask phone middle digits by default (P1 UX).  
4. Logs use IDs not full phone when possible.

### 9.4 User rights (product backlog)

| Right | Phase | Mechanism |
| :--- | :--- | :--- |
| Access / export org data | P1 | Owner export job |
| Delete / anonymize end-user phone | P1 | Admin tool + hash null |
| Breach notice | Ops | Incident runbook §11 |

---

## 10. Secure defaults — SaaS vs self-host

### 10.1 SaaS (`*.syntropy.io`)

| Control | Default |
| :--- | :--- |
| TLS | Required everywhere public; HSTS on api/wifi/app |
| DB | Private subnet; PgBouncer; no public 5432 |
| FR | Public 1812/1813 only; host firewall; monitoring |
| WG | Public 51820 only; hub-agent private |
| Secrets | Cloud KMS; no secrets in git |
| CORS | Only `https://gate.syntropy.io`, `https://app.syntropy.io` (+ staging) |
| Auth | RS256 JWT; short TTL |
| Multi-tenant RADIUS | Org-scoped secret + NAS-Identifier reject unknown; **no** global shared secret in prod |
| Backups | Encrypted; RPO ≤ 24h; access logged |
| Feature flags | Socket mode off until Phase 4; lab secret flag off |

### 10.2 Self-host

| Control | Default |
| :--- | :--- |
| Compose | Bind API to reverse proxy only; publish 443, 1812/1813, 51820 intentionally |
| Master key | `SYNTROPY_MASTER_KEY` required at boot; refuse start if missing/weak |
| JWT | HS256 allowed with strong secret ≥ 32 bytes |
| Single-tenant FR | Catch-all + org secret OK |
| `LAB_SINGLE_RADIUS_SECRET` | Off; document danger |
| Updates | Operator responsibility; pin image digests |
| Next.js | Still **no** secrets; same API boundary |

### 10.3 Development / lab

| Control | Default |
| :--- | :--- |
| Paystack test keys | Only in staging secrets manager |
| Lab RADIUS secret flag | Allowed for single-router benches |
| Production data | Never on laptops unencrypted |

---

## 11. Incident response notes

### 11.1 Severity triage

| Sev | Examples | Response target |
| :--- | :--- | :--- |
| SEV-1 | Paystack secret leak; mass free access; wallet drain | Immediate page; contain &lt; 1h |
| SEV-2 | Single-org secret leak; CoA abuse; FR flood | Same day |
| SEV-3 | XSS without proven data loss; rate-limit gap | Next sprint fix |

### 11.2 Suspected Paystack secret leak

```
1. Contain: owner rotates secret in Paystack dashboard
2. Syntropy: PUT /v1/orgs/me/paystack with new secret (re-encrypt)
3. Rotate webhook_path_token (update Paystack webhook URL)
4. Review payments created in leak window for anomalies
5. Invalidate not required for JWT (unrelated) unless API keys stolen too
6. Postmortem; NDPR assess personal data exposure (usually card data not held)
```

### 11.3 RADIUS secret compromise

```
1. Generate new org RADIUS secret
2. Update app envelope store
3. Rematerialize FR client secret
4. Re-bootstrap all org routers (.rsc) — coordinate downtime window
5. Monitor for Accept spikes from unexpected NAS-Identifiers
```

### 11.4 JWT signing key compromise

```
1. Rotate signing key (kid / dual-verify window)
2. Invalidate all refresh tokens
3. Force re-login members/agents
4. Audit admin actions during window
```

### 11.5 WG private key / hub compromise

```
1. Remove peer from hub; generate new keypair; re-bootstrap router
2. If hub-agent compromised: rotate mTLS CA/certs; audit CoA logs; verify NAS firewall
3. Assume CoA could have disconnected users — integrity of money still from PG
```

### 11.6 Voucher batch leak (print left unattended)

```
1. Void unredeemed codes in batch if possible
2. Monitor redeem velocity
3. Agent process training
```

### 11.7 Key rotation schedule (preventive)

| Material | Cadence |
| :--- | :--- |
| Paystack secrets | On staff turnover / suspicion; no forced monthly |
| RADIUS org secret | 90–180 days or on staff turnover |
| JWT signing keys | 90 days with overlap |
| CMK / master key | Annual + dual-decrypt window |
| Hub mTLS | Annual or on incident |
| Webhook path tokens | On credential rotate |

---

## 12. Security checklist by PR phase

Use as PR template / release gate. Checkboxes are **required** unless marked optional.

### 12.1 Phase 0 — Foundations (PR-01…05)

- [ ] No secrets committed; `.env.example` has placeholders only  
- [ ] Envelope encrypt/decrypt unit tests; plaintext not in PG for Paystack  
- [ ] JWT middleware rejects missing/invalid/expired; role tests  
- [ ] Cross-org resource access returns 404  
- [ ] DB roles sketched: app vs migrate vs radius  
- [ ] TLS termination documented for api/wifi/app  
- [ ] Structured log redaction for Authorization  

### 12.2 Phase 0.5 / Fleet & AAA lab (PR-06…09)

- [ ] Bootstrap secrets one-time; audit on bootstrap  
- [ ] WG private key not re-stored in app after delivery  
- [ ] Hub-agent **mTLS only**; CoA endpoint not public  
- [ ] NAS dual-store: FR secret not readable by public API role  
- [ ] `nas_identifier` unique; unknown NAS-Identifier reject when flag on  
- [ ] `.rsc` walled garden includes `gate.syntropy.io` / `api.syntropy.io` / Paystack  
- [ ] RouterOS API not exposed on public WAN in template firewall  

### 12.3 Phase 1 — Pay & RADIUS (PR-10…14)

- [ ] Amount only from package snapshot (test mid-flight price edit)  
- [ ] Webhook HMAC-SHA512 constant-time; raw body  
- [ ] Idempotent payment insert (replay test)  
- [ ] Amount mismatch does not provision  
- [ ] Webhook ACK path has no SMS/RADIUS/Paystack outbound  
- [ ] Outbox transactional with payment  
- [ ] `e_<uuid>` + random password; Session-Timeout remaining  
- [ ] hotspot_login once-only race test  
- [ ] Next.js has **zero** Paystack secrets; Popup uses public key + kobo amount  
- [ ] Portal rate limits enforced  
- [ ] CI secret grep on `apps/web`  

### 12.4 Phase 2 — Grace, CoA, comms (PR-15…23)

- [ ] Grace only after intent; rate limits MAC/IP/phone  
- [ ] Sweeper revoke + CoA disconnect unpaid grace  
- [ ] Upgrade CoA over WG only; secret not logged  
- [ ] Restore token hashed at rest  
- [ ] Termii DND only for transactional; tokens envelope  
- [ ] Telegram commands bound to org chat_id  
- [ ] Refund/dispute → revoke path (not silent no-op)  
- [ ] Manual verify admin-only + audit  

### 12.5 Phase 3 — Agents & P&L (PR-24…26)

- [ ] Concurrent wallet debit load test: never negative  
- [ ] Idempotency-Key on top-up and batch  
- [ ] Voucher codes hashed; list API no full codes  
- [ ] Agent JWT cannot hit admin credential routes  
- [ ] Print payload does not re-fetch full codes after first response  

### 12.6 Phase 4 — PPPoE & socket (PR-27…28)

- [ ] PPPoE credential once-only same as hotspot  
- [ ] Socket mode **only** over WG; timeouts/errors classified  
- [ ] Parity revoke kicks active sessions  

### 12.7 GA hardening (PR-29…30)

- [ ] Security review sign-off (this doc + HLD §12)  
- [ ] OpenAPI published; no secret fields in schemas  
- [ ] Self-host compose: master key required; ports documented  
- [ ] Backup encryption verified  
- [ ] Incident runbooks linked in ops  
- [ ] Load test 100 concurrent checkouts without money bugs  
- [ ] Dependency vulnerability scan clean / waived  

---

## 13. Secure coding requirements (Go API)

| Rule | Detail |
| :--- | :--- |
| SQL | Parameterized only (pgx) |
| Crypto | `crypto/rand`; no `math/rand` for secrets |
| Compare | `subtle.ConstantTimeCompare` for HMAC and tokens |
| HTTP | Timeouts on all outbound clients (Paystack 10s, hub 3s CoA path) |
| Body limits | Webhook and public POSTs capped |
| Errors | Stable `error.code`; no stack traces to clients |
| Migrations | Least-privilege migrate user; no app role DDL in prod |
| Dependencies | Pin versions; review crypto libs |

---

## 14. Network allowlist summary (SaaS edge)

| Port | Proto | Public | Notes |
| :--- | :--- | :--- | :--- |
| 443 | TCP | Yes | api, wifi, app |
| 1812 | UDP | Yes | RADIUS Auth — monitor abuse |
| 1813 | UDP | Yes | RADIUS Acct |
| 51820 | UDP | Yes | WG hub |
| 5432 | TCP | **No** | PG |
| 8728/8729 | TCP | **No** | RouterOS — WG only |
| 1700 | UDP | **No** to cloud public; NAS accepts from hub WG only | CoA |
| hub-agent HTTP | TCP | **No** | mTLS internal |

---

## 15. Mapping to PRD NFR-SEC

| PRD | This document |
| :--- | :--- |
| NFR-SEC-01 TLS | §10, §14 |
| NFR-SEC-02 KMS envelope | §7 |
| NFR-SEC-03 Webhook verify | §5.2, §12.3 |
| NFR-SEC-04 Portal rate limits | §8 |
| NFR-SEC-05 RBAC in Go | §6 |
| NFR-SEC-06 Voucher hash + lock | §5.7, §12.5 |
| NFR-SEC-07 NDPR | §9 |
| NFR-SEC-08 Self-host secrets | §7.2, §10.2 |

---

## 16. Residual risks (accepted with monitoring)

| Risk | Why accepted | Compensating control |
| :--- | :--- | :--- |
| Public RADIUS UDP | CGNAT Auth reliability | Strong secrets; NAS-ID; rate limits; metrics |
| FR operational plaintext secret | FR needs it | Disk crypto; roles; rotation |
| Grace free bandwidth ≤ 5m | Bank transfer UX | Rate limits; KPI &lt; 0.5% unpaid grace |
| Cleartext-Password in radcheck | Hotspot PAP / MikroTik | Once-only handoff; short sessions; revoke |
| XSS → one-time password theft | Web risk | CSP; short-lived reveal; regenerate API |

---

## 17. References

1. `docs/prd/2026-08-03-syntropy-prd.md` — NFR-SEC, FR-AUTH, FR-PAY  
2. `docs/design/2026-08-03-syntropy-hld-interface-spec.md` — trust boundaries, interfaces, rate limits  
3. `docs/design/lld/2026-08-03-syntropy-lld-critical-modules.md` — module-level failure handling  
4. `docs/2026-08-01-syntropy-system-redesign.md` — KD matrix, schema  
5. Paystack webhook signature documentation  
6. OWASP ASVS (application verification) — selective use  
7. NDPR (Nigeria Data Protection Regulation) — operator compliance context  

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial Syntropy security design / lightweight threat model |

---

*End of Security Design v1.0.0 — Syntropy*
