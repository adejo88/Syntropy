# Syntropy Domain Model & Ubiquitous Language

| Field | Value |
| :--- | :--- |
| **Document type** | Domain model / ubiquitous language |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Status** | Implementation-ready |
| **Date** | 2026-08-03 |
| **Audience** | Go API implementers, workers, UI clients, QA |
| **Authority** | Product meaning; schema columns → `docs/design/2026-08-03-syntropy-data-model.md`; wire → `docs/api/openapi-v1.yaml` |
| **Sources** | PRD v1.0.0 · HLD v1.2.0 · redesign v4.1.0 |

---

## 1. Purpose

This document freezes **bounded contexts**, **aggregates**, **invariants**, **value objects**, **state machines**, and **domain events** for Syntropy. Code packages, table names, and OpenAPI schemas should use these terms without redefinition.

**Money:** all amounts are **int64 kobo** (100 kobo = ₦1). Never float, never naira decimals in storage.

**Tenancy:** every business entity belongs to an **Organization**. Cross-org access is a hard bug.

---

## 2. Bounded Contexts

| Context | Owns | Does not own |
| :--- | :--- | :--- |
| **Identity / Tenancy** | User, OrgMember, Organization profile, roles, audit_logs, grace_policy | Payments, RADIUS rows |
| **Fleet** | Site, Router, nas_identifier, portal_slug, WireGuard peer desired state, enforcement_mode, bootstrap materialization | Entitlement lifecycle, pricing |
| **Catalog** | Package (hotspot \| pppoe), price/duration/rate/data | Snapshots on paid intents (immutable copy lives in Payments) |
| **Payments** | PaymentIntent, Payment, package_snapshot on intent, three clocks, Paystack reference mapping | RADIUS write (enqueues Access/AAA) |
| **Access / AAA** | Entitlement, SessionBinding, restore_token, RADIUS username convention, credential reveal once | Money settlement, package catalog CRUD |
| **Agents / Vouchers** | Agent, wallet_balance, WalletLedger, Voucher, batch issue, redeem path into Access | Org member RBAC |
| **Comms** | Comms credentials config, NotificationLog, outbox send_* handlers | Business state transitions that trigger messages |
| **Finance / P&L** | ExpenseLedger, revenue report projections over payments | Agent wallet (Agents context) |

### 2.1 Context map (integration style)

| From → To | Style | Contract |
| :--- | :--- | :--- |
| Payments → Access | Saga + outbox | `provision` / `upgrade` / `revoke` events |
| Agents → Access | Command on redeem | Create entitlement skeleton + `provision` |
| Access → Fleet | Read | Resolve router, nas_identifier, hotspot_login_base_url |
| Payments → Catalog | Snapshot at intent create | PackageSnapshot VO frozen on intent |
| All money contexts → Identity | AuthZ | org_id + role / agent_id from JWT |
| Access → FreeRADIUS | ACL (anti-corruption) | radcheck / radreply / nas materialization |
| Payments → Paystack | ACL | Initialize / verify / webhook HMAC |

---

## 3. Aggregate Roots & Entities

### 3.1 Identity / Tenancy

#### Organization (AR)

| Field (concept) | Notes |
| :--- | :--- |
| id | UUID |
| name | Display |
| status | `active` \| `suspended` \| `deleted` (soft) |
| grace_policy | GracePolicy VO |
| org_radius_secret | Envelope-encrypted; org-scoped packet-auth secret for FR catch-all |
| created_at | |

**Invariants**

1. Org is the tenancy root; sites, packages, agents, intents, entitlements reference `org_id`.
2. Soft-delete does not hard-cascade secrets until purge job.
3. `grace_policy` always valid JSON (defaults applied on create).

#### User (entity, global identity)

| Field | Notes |
| :--- | :--- |
| id | UUID |
| email | Unique, lowercased |
| password_hash | Argon2id / bcrypt |
| status | `active` \| `disabled` |
| created_at | |

**Invariants:** email unique platform-wide; password never stored plaintext.

#### OrgMember (entity under Organization)

| Field | Notes |
| :--- | :--- |
| org_id, user_id | Composite membership |
| role | `owner` \| `admin` \| `cashier` \| `viewer` |
| status | `active` \| `invited` \| `disabled` |

**Invariants**

1. At least one `owner` while org is active (enforce on demote/remove).
2. RBAC enforced in API middleware, not UI-only.
3. Role matrix (normative Phase 1):

| Capability | owner | admin | cashier | viewer |
| :--- | :---: | :---: | :---: | :---: |
| Manage members / credentials | ✓ | ✓* | | |
| CRUD sites/routers/packages | ✓ | ✓ | | read |
| Wallet top-up / void voucher | ✓ | ✓ | | |
| Issue vouchers (if also agent) | — | — | via agent JWT | |
| Revoke/extend entitlement | ✓ | ✓ | | |
| View reports / audit | ✓ | ✓ | limited | ✓ |
| Create payment (portal) | public | public | public | public |

\* admin may update credentials; only owner can transfer ownership (P1).

#### AuditLog (entity, append-only)

Actor (user or system), action, entity_type, entity_id, metadata JSON, created_at. Never update/delete from app.

---

### 3.2 Fleet

#### Site (AR under org)

| Field | Notes |
| :--- | :--- |
| id, org_id, name | Unique (org_id, name) |

#### Router (AR under org / site)

| Field | Notes |
| :--- | :--- |
| id, org_id, site_id | |
| name | Unique (org_id, name) |
| portal_slug | Unique platform-wide; used as `{routerSlug}` in portal URLs |
| nas_identifier | Unique platform-wide; `nf-` + 12 hex of router UUID (or full UUID) |
| enforcement_mode | `radius` \| `socket` |
| hotspot_login_base_url | e.g. `http://10.10.0.1/login` |
| wg_public_key, wg_allowed_ip | Peer config |
| radius_secret_ciphertext… | Optional denorm of org secret; bootstrap uses org secret |
| api_user/pass ciphertext | Socket mode |
| status | `pending` \| `online` \| `offline` \| `disabled` |
| last_handshake_at | From hub-agent peer list |

**Invariants**

1. `nas_identifier` NOT NULL and UNIQUE.
2. `portal_slug` NOT NULL, UNIQUE, URL-safe `[a-z0-9-]{3,64}`.
3. Bootstrap is the only path that reveals WG private key / RADIUS secret plaintext once.
4. FreeRADIUS operational `nas.secret` plaintext written only by fleet/radiuswriter materialization.

---

### 3.3 Catalog

#### Package (AR under org)

| Field | Notes |
| :--- | :--- |
| name | Unique (org_id, name, service_type) |
| service_type | `hotspot` \| `pppoe` |
| price_kobo | ≥ 5000 |
| duration_sec | > 0 |
| data_bytes | NULL = unlimited |
| rate_limit | RateLimit string (MikroTik format) |
| shared_users | ≥ 1 |
| active | Portal lists only active |

**Invariants:** live package edits never change historical PaymentIntent / Voucher / Entitlement snapshots.

---

### 3.4 Payments

#### PaymentIntent (AR)

| Field | Notes |
| :--- | :--- |
| org_id, router_id, package_id | package_id is catalog ref; pricing from snapshot |
| amount_kobo, currency | currency always `NGN` Phase 1 |
| package_snapshot | PackageSnapshot VO |
| paystack_reference | Unique |
| status | See state machine §5.1 |
| channel | `card` \| `ussd` \| `bank_transfer` \| null |
| phone, email, mac, client_ip | Optional PII / binding hints |
| va_* | Bank transfer VA fields |
| grace_access_until, grace_consumed | |
| payment_intent_expires_at | Clock 2 |
| late_fulfill_until | Set when paid (paid_at + policy days) |

**Invariants**

1. `package_snapshot` immutable after insert.
2. `amount_kobo` equals snapshot price at create (no client-supplied amount).
3. Grace grant only if intent exists, policy enabled, rate limits pass, and channel path allows grace.
4. Unique `paystack_reference`.

#### Payment (entity under intent / org)

| Field | Notes |
| :--- | :--- |
| paystack_reference | Unique |
| paystack_transaction_id | Unique numeric |
| amount_kobo, channel, paid_at | |
| raw_event | JSONB audit of webhook body |

**Invariants:** insert is idempotent on paystack ids; one successful payment row per successful charge.

---

### 3.5 Access / AAA

#### Entitlement (AR) — access identity

| Field | Notes |
| :--- | :--- |
| id | UUID; Hotspot radius username = `e_<uuid>` |
| org_id, router_id?, site_id? | |
| service_type | `hotspot` \| `pppoe` |
| source | `payment` \| `voucher` \| `grace` \| `admin` \| `recharge` |
| source_id | Intent / voucher / admin actor ref |
| package_snapshot | Frozen limits |
| starts_at, expires_at | Wall clock |
| bytes_limit, bytes_used | |
| status | See §5.2 |
| restore_token_hash | |
| phone | Optional |
| pppoe_username | PPPoE plane |
| credentials_delivered_at | Once-only reveal stamp |

**Invariants**

1. Entitlement UUID is the access identity; MAC is **not** the identity.
2. Skeleton rows start as `pending_fulfillment` until RADIUS/socket provision succeeds.
3. Password plaintext **not** stored in app DB; only FreeRADIUS `radcheck` Cleartext-Password (preferred).
4. `credentials_delivered_at` set on first successful portal reveal; regenerate clears it.
5. `revoked` and terminal expiry are not re-opened; issue a new entitlement instead.
6. Grace entitlements use short Session-Timeout ≤ remaining grace wall clock.

#### SessionBinding (entity, 1:1 entitlement)

Holds CoA identity: radius_username, mac, framed_ip, nas_id, nas_identifier, nas_ip_address, acct_session_id, wg_coa_target_ip.

**Invariants:** `radius_username` globally unique; `acct_session_id` preferred for CoA when present.

---

### 3.6 Agents / Vouchers

#### Agent (AR under org)

| Field | Notes |
| :--- | :--- |
| name, phone | Unique (org_id, phone) |
| pin_hash | Agent auth |
| wallet_balance_kobo | ≥ 0 always |
| commission_rate | Display / optional calc |
| status | `active` \| `disabled` |

**Invariants**

1. Wallet never negative (CHECK + atomic `UPDATE … WHERE balance >= amount`).
2. Agent JWT scoped to agent APIs only (not full org admin).

#### WalletLedger (entity, append-only)

entry_type: `topup` \| `voucher_issue` \| `adjustment` \| `reversal`; amount_kobo; balance_after_kobo; idempotency_key unique per org.

**Invariants:** every balance mutation appends exactly one ledger row in the same transaction.

#### Voucher (entity / AR by code within org)

| Field | Notes |
| :--- | :--- |
| code_hash | SHA-256 or argon of full code |
| code_hint | Printable prefix/suffix only |
| package_snapshot, price_kobo | |
| status | See §5.3 |
| reseller_id, batch_id | |
| redeemed_entitlement_id | |

**Invariants**

1. Redeem once under transaction lock; status → `redeemed`.
2. Full code returned only at issue time (batch response); thereafter hash + hint.
3. Redeem creates entitlement **or** top-up existing active account per org policy.

---

### 3.7 Comms

#### CommsCredentials (config AR / org)

Encrypted Termii / WhatsApp / Telegram tokens; sender_id; telegram_chat_id bind.

#### NotificationLog (entity)

channel, recipient, event_type, status, provider_ref — append-only delivery audit.

---

### 3.8 Finance / P&L

#### ExpenseLedger (entity under org)

category: `bandwidth_transit` \| `tower_rent` \| `electricity_fuel` \| `hardware` \| `staff_salary` \| `other`; amount_kobo > 0; expense_date.

**Invariants:** single-sided operational spend (not dual GL). Revenue = sum of successful payments for range; P&L = revenue − expenses.

---

### 3.9 Platform infrastructure (cross-cutting)

#### Outbox (entity)

aggregate_type, aggregate_id, event_type, payload, status, attempts, next_attempt_at.

Claim: `FOR UPDATE SKIP LOCKED`. Side effects after money/access mutations **must** go through outbox (NFR-REL-01).

#### PaystackCredential (config AR / org)

public_key, secret envelope fields, webhook_path_token unique. Secret never re-displayed after write.

---

## 4. Value Objects

### 4.1 MoneyKobo

```
MoneyKobo = int64  // ≥ 0 for balances; package price ≥ 5000
Currency  = "NGN"  // Phase 1 fixed
```

Display: divide by 100 for ₦ only in UI/SMS; storage and API wire use kobo.

### 4.2 PackageSnapshot

Immutable JSON captured at PaymentIntent create, voucher issue, or entitlement grant:

```json
{
  "package_id": "uuid",
  "name": "1 Hour 2M",
  "service_type": "hotspot",
  "price_kobo": 50000,
  "duration_sec": 3600,
  "data_bytes": null,
  "rate_limit": "2M/5M",
  "shared_users": 1
}
```

**Rule:** fulfillment always reads snapshot, never live `packages` row.

### 4.3 GracePolicy

```json
{
  "enabled": true,
  "max_duration_sec": 300,
  "grace_grants_per_mac_per_hour": 3,
  "grace_grants_per_ip_per_hour": 5,
  "grace_grants_per_phone_per_day": 10,
  "payment_intent_ttl_sec": 3600,
  "late_fulfill_days": 7
}
```

Defaults applied if keys missing. Org PATCH may update.

### 4.4 RateLimit

Opaque MikroTik rate-limit string, e.g. `2M/5M` or full burst form  
`2M/5M 3M/8M 1M/2M 15/15 8 1M/1M`. Validated as non-empty; semantic parse optional (pass-through to RADIUS `Mikrotik-Rate-Limit`).

### 4.5 ThreeClocks (on PaymentIntent)

| Clock | Field | Default |
| :--- | :--- | :--- |
| Grace access | `grace_access_until` | now + `max_duration_sec` when grace granted |
| Intent expiry | `payment_intent_expires_at` | now + `payment_intent_ttl_sec` |
| Late fulfill | `late_fulfill_until` | `paid_at + late_fulfill_days` |

### 4.6 HotspotLogin (wire VO)

```json
{
  "username": "e_<entitlement_uuid>",
  "password": "<one-time-reveal or omitted>",
  "login_url": "http://10.10.0.1/login",
  "login_method": "http_pap_form",
  "dst": "http://gate.syntropy.io/connected"
}
```

### 4.7 EnvelopeSecret

`ciphertext`, `dek_wrapped`, `kms_key_id`, `key_version` — never log plaintext.

### 4.8 NasIdentifier

Globally unique string: default `nf-` + first 12 hex chars of router UUID (no dashes). Carried as RADIUS `NAS-Identifier`.

### 4.9 RadiusUsername

| Service | Format |
| :--- | :--- |
| Hotspot | `e_` + lowercase entitlement UUID |
| PPPoE | `{org_slug}_{n}` or policy namespaced unique |

---

## 5. State Machines

### 5.1 PaymentIntent

```
[*] → created
created → checkout_opened
created → awaiting_customer_payment
checkout_opened → awaiting_customer_payment
awaiting_customer_payment → grace_active
awaiting_customer_payment → paid
grace_active → paid
grace_active → grace_expired
awaiting_customer_payment → payment_rejected
awaiting_customer_payment → expired
grace_expired → paid          # late bank transfer still allowed until intent expiry / late path
grace_expired → expired
paid → fulfillment_pending
fulfillment_pending → fulfilled
fulfilled → refunded
fulfilled → disputed
paid → refunded
paid → disputed
```

| Transition | Trigger |
| :--- | :--- |
| → `checkout_opened` | Client signals open (optional) |
| → `awaiting_customer_payment` | Paystack initialize OK (esp. bank_transfer VA) |
| → `grace_active` | `POST .../grace` + entitlement provision path |
| → `paid` | Verified `charge.success` or manual verify |
| → `fulfillment_pending` | Same TX as payment insert (or immediately after) |
| → `fulfilled` | Worker RADIUS/socket success |
| → `grace_expired` | Sweeper after grace clock |
| → `payment_rejected` | Failed/reject webhook |
| → `expired` | Intent TTL unpaid |
| → `refunded` / `disputed` | Refund/dispute events + revoke path |

**Illegal:** client-supplied status; skip paid for free permanent access; grace without intent.

### 5.2 Entitlement

```
[*] → pending_fulfillment
pending_fulfillment → grace
pending_fulfillment → active
grace → active                 # upgrade after pay
grace → expired                # grace wall clock
grace → revoked
active → expired
active → revoked
expired → [*]                  # terminal
revoked → [*]                  # terminal
```

| Status | Meaning |
| :--- | :--- |
| `pending_fulfillment` | Row exists; RADIUS not written |
| `grace` | Temporary access; short Session-Timeout |
| `active` | Full paid/voucher/admin access |
| `expired` | Past expires_at or grace ended |
| `revoked` | Admin / refund / dispute / data-cap |

Intent status `fulfillment_pending` is **independent** of entitlement status.

### 5.3 Voucher

```
[*] → unused
unused → redeemed
unused → void
unused → expired
redeemed → [*]
void → [*]
expired → [*]
```

Redeem only from `unused` with code match and optional expiry check.

### 5.4 Outbox event

```
[*] → pending
pending → processing
processing → done
processing → pending          # retry with backoff, attempts++
processing → dead             # max attempts
```

Claim atomically; handlers must be idempotent.

---

## 6. Domain Events → Outbox `event_type`

| event_type | Aggregate | Payload essentials | Handler |
| :--- | :--- | :--- | :--- |
| `provision` | entitlement | entitlement_id, org_id, service_type, snapshot attrs | Write radcheck/radreply or socket user; set status grace\|active |
| `upgrade` | entitlement | entitlement_id, new timeout/rate/bytes | Update radreply + CoA |
| `revoke` | entitlement | entitlement_id, reason | Delete/reject RADIUS + DM |
| `coa_disconnect` | entitlement | binding fields | DM only |
| `send_sms` | notification | to, body template, org_id | Termii DND |
| `send_whatsapp` | notification | to, template | WA gateway |
| `send_telegram` | notification | chat_id, text | Bot API |

**Enqueue rules**

- Webhook `charge.success`: payment insert + entitlement skeleton (`pending_fulfillment`) + `provision` or `upgrade` if grace exists.
- Grace grant: skeleton + `provision` (short attrs).
- Redeem: skeleton + `provision`.
- Admin revoke/extend/regenerate: appropriate outbox + audit_log.
- SMS must not block fulfill (NFR-REL-05): enqueue `send_sms` after commit; payment still succeeds if SMS fails.

---

## 7. Core Domain Rules (cross-context)

1. **BYOK:** Paystack secret is tenant-owned; Syntropy never holds end-customer settlement funds.
2. **Idempotency:** money POSTs require `Idempotency-Key`; payments unique on Paystack ids; wallet unique on (org_id, idempotency_key).
3. **Webhook ACK first:** verify HMAC → short TX → 2xx; heavy work via outbox.
4. **Grace not free forever:** rate-limited; short Session-Timeout; revoke on grace_expired if unpaid.
5. **MAC is binding only:** restore via token/OTP re-binds session_bindings.
6. **Shared Hotspot handoff:** all sources (paid, grace, voucher, restore, admin re-issue) use same `HotspotLogin` once-only rules.
7. **Offline resilience:** NAS enforces absolute Session-Timeout even if WG/API down.
8. **Wallet:** double-entry style append-only ledger + atomic balance (not full dual-sided GL).

---

## 8. Anti-Corruption Layers

### 8.1 Paystack

| External concept | Syntropy model |
| :--- | :--- |
| amount (kobo int) | MoneyKobo |
| reference | paystack_reference on intent + payment |
| transaction id | paystack_transaction_id UNIQUE |
| `charge.success` | Payment + intent paid → fulfill saga |
| `x-paystack-signature` | HMAC-SHA512(body, tenant secret) |
| Initialize `channels` | Maps to intent channel / bank_transfer VA fields |
| Popup `amount` | API returns `amount_kobo`; Next.js maps to Paystack `amount` |

**ACL rules**

- Never trust client amount; re-read intent amount for verify.
- Ignore unknown events with 200 + log.
- Tenant secret decrypted only in API process memory.
- Path token selects org credential before HMAC.

### 8.2 FreeRADIUS

| External table / attr | Syntropy model |
| :--- | :--- |
| User-Name | RadiusUsername (`e_<uuid>`) |
| Cleartext-Password | Generated secret; app prefers no plaintext column |
| Session-Timeout | Remaining wall seconds from expires_at |
| Mikrotik-Rate-Limit | RateLimit VO |
| Mikrotik-Recv/Xmit-Limit | data_bytes split / total policy |
| Simultaneous-Use | shared_users |
| Acct-Interim-Interval | 120 |
| nas shortname/nasname | nas_identifier |
| nas.secret | **Operational plaintext** dual-store (see data model) |
| radacct | Accounting only; IF-WRK-ACCT updates bytes_used / bindings |

**ACL rules**

- FreeRADIUS must not own pricing or payment logic.
- App writes radcheck/radreply; FR only writes radacct.
- CGNAT: do not match clients by public IP alone; NAS-Identifier + org/catch-all secret recipe (HLD §9.4.1.1).
- CoA/DM not originated by FreeRADIUS in Phase 1; hub-agent over WG.

### 8.3 MikroTik (brief)

Hotspot login is HTTP PAP form to `login_url` with username/password from HotspotLogin. Socket mode maps package fields to ROS user properties (Phase 4). User data plane never traverses Syntropy cloud.

---

## 9. Glossary

| Term | Definition |
| :--- | :--- |
| **Syntropy** | Product brand (Salanium Technologies). Suite: Core, Edge, Gate, Radius, Ledger, Pulse. Hosts: `api.syntropy.io`, `gate.syntropy.io`, `app.syntropy.io`, `radius.syntropy.io` |
| **Salanium Technologies** | Parent company of Syntropy |
| **Syntropy Core** | Go API + PostgreSQL + KMS control plane |
| **Syntropy Edge** | Router agents, tunnels, telemetry uplink |
| **Syntropy Gate** | Captive portal (packages + payments) |
| **Syntropy Radius** | Managed FreeRADIUS AAA |
| **Syntropy Ledger** | Billing engine / financial truth |
| **Syntropy Pulse** | Real-time telemetry dashboard |
| **Organization** | Tenancy root (WISP / operator) |
| **BYOK** | Bring Your Own Key — tenant Paystack keys |
| **Kobo** | NGN minor unit; int64 storage |
| **Package** | Sellable plan (duration, rate, data, price) |
| **PackageSnapshot** | Immutable plan copy on intent/voucher/entitlement |
| **PaymentIntent** | Checkout attempt with clocks and snapshot |
| **Payment** | Verified successful charge record |
| **Entitlement** | Server-side right to access; primary access identity |
| **SessionBinding** | MAC / IP / Acct-Session-Id bind to entitlement |
| **Grace** | Short temporary access while bank transfer pending |
| **Three clocks** | Grace window, intent TTL, late fulfill window |
| **NAS** | Network Access Server (MikroTik) |
| **nas_identifier** | Stable NAS-Identifier string per router |
| **portal_slug** | Public path key for captive portal package list |
| **RADIUS-first** | Default enforcement via FreeRADIUS SQL |
| **Socket mode** | RouterOS API fulfillment for micro sites |
| **Outbox** | Transactional async event table |
| **CoA / DM** | Change-of-Authorization / Disconnect-Message |
| **HotspotLogin** | Once-reveal PAP credentials for captive login |
| **Agent** | Reseller with prepaid wallet |
| **Voucher** | Redeemable code → entitlement or top-up |
| **Wallet ledger** | Append-only agent balance history |
| **Expense ledger** | Operational P&L costs |
| **Walled garden** | Domains reachable before auth on Hotspot |
| **Restore token** | Secret for re-binding after MAC change (hashed at rest) |

---

## 10. Package / module alignment (Go)

| Domain context | Logical package |
| :--- | :--- |
| Identity / Tenancy | `auth`, `orgs`, `audit` |
| Fleet | `fleet` |
| Catalog | `packages` |
| Payments | `payments`, `webhooks` |
| Access / AAA | `entitlements`, `portal`, `radiuswriter`, `coa`, `acctsync` |
| Agents / Vouchers | `agents` |
| Comms | `comms` |
| Finance | `reports` (+ expenses) |
| Cross-cut | `outbox`, `credentials`, `health` |

---

## 11. Related documents

| Doc | Role |
| :--- | :--- |
| `docs/prd/2026-08-03-syntropy-prd.md` | Requirements (FR-*) |
| `docs/design/2026-08-03-syntropy-hld-interface-spec.md` | Interfaces & sequences |
| `docs/design/2026-08-03-syntropy-data-model.md` | Authoritative DDL |
| `docs/api/openapi-v1.yaml` | HTTP contract |
| `docs/2026-08-01-syntropy-system-redesign.md` | Historical redesign + RADIUS maps |

---

*End of domain model v1.0.0 — Syntropy*
