# Captive Portal System Design — Syntropy MikroTik Billing Platform

**Author:** System Design Engineering  
**Date:** 2026-08-26  
**Status:** LIVING DOCUMENT  
**Codebase Version:** v4.1.0  

---

## Table of Contents

1. [Executive Summary](#1-executive-summary)
2. [System Overview & Topology](#2-system-overview--topology)
3. [Component Architecture](#3-component-architecture)
4. [Device Discovery & Captive Detection (RFC 8908/8910)](#4-device-discovery--captive-detection-rfc-89088910)
5. [Portal Frontend Architecture](#5-portal-frontend-architecture)
6. [Payment & Access Lifecycle](#6-payment--access-lifecycle)
7. [Voucher Redemption Flow](#7-voucher-redemption-flow)
8. [RADIUS Provisioning Pipeline](#8-radius-provisioning-pipeline)
9. [Grace Access (Bank Transfer UX)](#9-grace-access-bank-transfer-ux)
10. [Session Restore & MAC Roaming](#10-session-restore--mac-roaming)
11. [MikroTik NAS HTML Directory](#11-mikrotik-nas-html-directory)
12. [Walled Garden & Network Prerequisites](#12-walled-garden--network-prerequisites)
13. [Multi-Provider Payment Gateway](#13-multi-provider-payment-gateway)
14. [Security Model](#14-security-model)
15. [Data Model (Core Entities)](#15-data-model-core-entities)
16. [API Contract Summary](#16-api-contract-summary)
17. [Branding & White-Label Customization](#17-branding--white-label-customization)
18. [Operational Requirements](#18-operational-requirements)
19. [Sequence Diagrams](#19-sequence-diagrams)
20. [Known Edge Cases & Mitigations](#20-known-edge-cases--mitigations)

---

## 1. Executive Summary

The Syntropy Captive Portal is a **production-grade, RFC 8908-compliant** billing gateway for MikroTik hotspot and PPPoE networks. It enables end users to **purchase internet access via online payment or redeem pre-paid vouchers** and be **immediately connected** — with RADIUS credentials provisioned and delivered to the device within seconds of payment confirmation.

### Core Design Principles

| Principle | Implementation |
|:---|:---|
| **Instant access on payment** | Outbox-driven RADIUS provisioning pipeline triggers within milliseconds of webhook ACK |
| **Zero monetary leakage** | Integer Kobo math (`int64`), immutable package snapshots, idempotent webhook processing |
| **MAC-agnostic identity** | Entitlement UUID is the access root; MAC is a mutable session binding that survives randomization |
| **Multi-tenant isolation** | Organization-scoped BYOK payment keys; per-tenant webhook paths with HMAC-SHA512 |
| **Offline resilience** | MikroTik NAS enforces `Session-Timeout` locally; tunnel loss never erases paid expiration |
| **Standards compliance** | RFC 8908 state document, RFC 8910 Option 114 probes, WISPr XML for legacy CNAs |

### Supported Access Methods

| Method | Speed to Internet | User Journey |
|:---|:---|:---|
| **Card / USSD / Apple Pay** | ~3–8 seconds | Select plan → pay → auto-connect |
| **Bank Transfer** | ~5 seconds (grace) → full on webhook | Select plan → 5-min grace pass → full access on NIBSS settlement |
| **Voucher Code** | ~2–5 seconds | Enter code → auto-connect |
| **Session Restore** | ~1–3 seconds | Token auto-detected → re-authenticate |

---

## 2. System Overview & Topology

```
┌──────────────────────────────────────────────────────────────────────────┐
│  End-User Device                                                          │
│  (Phone / Laptop)                                                         │
│  ┌──────────────────┐   ┌─────────────────────┐   ┌──────────────────┐   │
│  │ OS CNA / Browser │──▶│ MikroTik login.html │──▶│ Gate Portal SPA  │   │
│  │ (captive detect) │   │ (NAS HTML dir)      │   │ (Next.js PWA)    │   │
│  └──────────────────┘   └─────────────────────┘   └───────┬──────────┘   │
└───────────────────────────────────────────────────────────┼──────────────┘
                                                            │ HTTPS
┌───────────────────────────────────────────────────────────▼──────────────┐
│                         Syntropy API (Go + Chi)                           │
│  ┌─────────┐ ┌──────────┐ ┌──────────┐ ┌─────────┐ ┌────────────────┐   │
│  │ Portal  │ │ Captive  │ │ Payments │ │  Grace  │ │  RADIUS Writer │   │
│  │ Handler │ │ Handler  │ │ Service  │ │ Service │ │  (Provisioner) │   │
│  └────┬────┘ └────┬─────┘ └────┬─────┘ └────┬────┘ └───────┬────────┘   │
│       │           │            │             │              │             │
│  ┌────▼───────────▼────────────▼─────────────▼──────────────▼─────────┐   │
│  │                      PostgreSQL 16                                 │   │
│  │  payment_intents │ entitlements │ session_bindings │ radcheck/reply │   │
│  └────────────────────────────────────────────────────────────────────┘   │
│       │                                                                   │
│  ┌────▼───────────────────────────────────────────────────────────────┐   │
│  │  Outbox Worker (poll loop)                                         │   │
│  │  Events: provision │ coa_disconnect │ send_sms │ verify_and_fulfill│   │
│  └────────────────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────────────┘
        │ RADIUS 1812/1813                │ WireGuard tunnel
        ▼                                 ▼
┌──────────────────┐            ┌─────────────────────┐
│   FreeRADIUS      │            │   MikroTik NAS      │
│   (SQL module)    │◀──────────│   Hotspot / PPPoE   │
│   radcheck/reply  │  Auth     │   RADIUS client     │
└──────────────────┘            └─────────────────────┘

External: Paystack │ Monnify │ OPay (BYOK per-tenant)
         Termii SMS │ WhatsApp API │ Telegram Bot
```

---

## 3. Component Architecture

### 3.1 Backend Services (Go)

| Package | Responsibility | Key Interfaces |
|:---|:---|:---|
| [`portal`](file:///Users/adejo/Documents/Syntropy/services/api/internal/portal) | Public portal HTTP handlers + RFC 8908 captive state | `Handler`, `CaptiveHandler` |
| [`payments`](file:///Users/adejo/Documents/Syntropy/services/api/internal/payments) | Intent lifecycle, provider-agnostic checkout, fulfillment saga | `Service.CreateIntent()`, `Service.MarkPaid()`, `Service.ConfirmIntent()` |
| [`radiuswriter`](file:///Users/adejo/Documents/Syntropy/services/api/internal/radiuswriter) | Write `radcheck`/`radreply` rows, session bindings, credential reveal | `Provisioner.ProcessProvision()`, `Provisioner.RevealCredentials()` |
| [`grace`](file:///Users/adejo/Documents/Syntropy/services/api/internal/grace) | Bank-transfer grace clock management, rate limiting, sweep | `Service.StartGrace()`, `Service.SweepExpired()` |
| [`restore`](file:///Users/adejo/Documents/Syntropy/services/api/internal/restore) | Session restore token issuance, redemption, MAC rebinding | `Service.IssueToken()`, `Service.Redeem()`, `Service.LoadSession()` |
| [`fleet`](file:///Users/adejo/Documents/Syntropy/services/api/internal/fleet) | Router/site management, hotspot HTML generation, NAS config | `Service.ResolveRouterBySlug()`, `HotspotLoginHTML()` |
| [`gateway`](file:///Users/adejo/Documents/Syntropy/services/api/internal/gateway) | Payment provider abstraction (Initialize, Verify, ParseWebhook) | `Gateway` interface, `Registry` |
| [`agents`](file:///Users/adejo/Documents/Syntropy/services/api/internal/agents) | Voucher generation, redemption, wallet ledger | `Service.RedeemVoucher()`, `Service.InsertPaidVoucher()` |
| [`credentials`](file:///Users/adejo/Documents/Syntropy/services/api/internal/credentials) | KMS envelope encryption for provider API keys | `Service.DecryptProvider()` |
| [`acctsync`](file:///Users/adejo/Documents/Syntropy/services/api/internal/acctsync) | RADIUS interim accounting sync, quota exhaustion checks | `QuotaExhausted()` |

### 3.2 Frontend (Next.js)

| Route | Purpose |
|:---|:---|
| [`/p/[slug]`](file:///Users/adejo/Documents/Syntropy/apps/web/src/app/(portal)/p/[slug]/page.tsx) | Main portal page — plan listing, phone input, voucher redeem, buy flow |
| [`/p/[slug]/stats`](file:///Users/adejo/Documents/Syntropy/apps/web/src/app/(portal)/p/[slug]/stats/page.tsx) | Live user session stats — data allowance, remaining countdown, live throughput |
| [`/p/[slug]/intent/[intentId]`](file:///Users/adejo/Documents/Syntropy/apps/web/src/app/(portal)/p/[slug]/intent/[intentId]/page.tsx) | Post-checkout return page — polls intent status, auto-connects on fulfillment |

### 3.3 NAS-Side HTML (MikroTik html-directory)

| File | Purpose |
|:---|:---|
| `login.html` | Splash page intercepting unauthenticated requests; redirects to Gate portal |
| `connect.html` | Auto-submits PAP POST to NAS `/login` with RADIUS credentials |
| `alogin.html` | Post-Access-Accept page; redirects to destination URL |
| `error.html` | Access-Reject display with "Try again" link |

> All four generated by [`HotspotHTML()`](file:///Users/adejo/Documents/Syntropy/services/api/internal/fleet/hotspot_login.go)

---

## 4. Device Discovery & Captive Detection (RFC 8908/8910)

### 4.1 Flow

```mermaid
sequenceDiagram
    participant Device as Device (iOS/Android/Win)
    participant NAS as MikroTik NAS
    participant API as Syntropy API
    participant Portal as Gate Portal

    Device->>NAS: HTTP probe (captive.apple.com / gstatic)
    NAS->>NAS: Hotspot intercepts → serves login.html
    Note over NAS: login.html meta-refresh + JS redirect to Gate portal with MikroTik vars
    NAS-->>Device: login.html (302/meta-refresh to Portal)
    Device->>Portal: GET /p/{slug}?mac=XX&ip=XX&link-login=XX
    Portal->>API: GET /v1/captive/{slug}?mac=XX  (RFC 8908)
    API-->>Portal: captive true/false + seconds-remaining
    Note over Portal: If captive=false, show "You're connected" banner
```

### 4.2 RFC 8908 Captive State Document

**Endpoint:** `GET /v1/captive/{routerSlug}[?mac=XX]`  
**Content-Type:** `application/captive-portal+json; charset=utf-8`  
**Source:** [`captive.go`](file:///Users/adejo/Documents/Syntropy/services/api/internal/portal/captive.go)

```json
// Unauthenticated device:
{
  "captive": true,
  "user-portal-url": "https://gate.example/p/lab-gate",
  "can-extend-session": true
}

// Authenticated device with active session:
{
  "captive": false,
  "user-portal-url": "https://gate.example/p/lab-gate",
  "can-extend-session": true,
  "seconds-remaining": 3580,
  "bytes-remaining": 1073741824
}
```

### 4.3 Session Validation Rules

A session is valid when **all** of these hold:
1. `status` is `active` or `grace`
2. `expires_at > NOW()`
3. Quota is **not** exhausted: `bytes_used < bytes_limit` (or `bytes_limit IS NULL` = unlimited)

> Implemented in [`captiveSessionValid()`](file:///Users/adejo/Documents/Syntropy/services/api/internal/portal/captive.go#L246-L254)

### 4.4 Device Identification Strategy

| Signal | Source | Priority |
|:---|:---|:---|
| `?mac=` query param | MikroTik `$(mac)` variable in login.html | Primary — lookup via `ByMAC()` |
| Client IP (`RemoteAddr`) | RFC 8910 Option 114 probe (no ?mac) | Fallback via `ByIP()` against `radacct.framedipaddress` |
| Entitlement UUID | Server-side identity | Canonical (MAC-agnostic) |

### 4.5 Caching & ETag

- **`Cache-Control: no-store`** — captive state is ephemeral
- **`ETag`** — SHA-256 of response body; supports `If-None-Match` for cheap 304 revalidation
- **Weak comparison** (`W/` prefix) is honored per RFC 8908 §3.3

---

## 5. Portal Frontend Architecture

### 5.1 Page State Machine

```mermaid
stateDiagram-v2
    [*] --> Loading: Page mount
    Loading --> PlansView: Packages loaded
    Loading --> ErrorView: Network error
    
    PlansView --> PhoneInput: User selects plan
    PlansView --> VoucherTab: User switches tab
    
    PhoneInput --> Checkout: Valid phone + Buy
    Checkout --> IntentPage: Redirect to provider
    
    VoucherTab --> VoucherRedeem: Enter code
    VoucherRedeem --> Provisioning: Code valid
    Provisioning --> Connected: Credentials ready
    
    IntentPage --> Polling: Return from checkout
    Polling --> Connected: Intent fulfilled
    Polling --> Failed: Payment failed/expired
    
    Connected --> AutoConnect: Auto-POST to NAS
    
    state PlansView {
        [*] --> CaptiveBanner: RFC 8908 check
        CaptiveBanner --> SessionRestore: Restore token found
        SessionRestore --> Connected: Token valid
    }
```

### 5.2 Key Frontend Features

| Feature | Implementation |
|:---|:---|
| **Phone persistence** | `localStorage` key `syntropy_portal_phone` — pre-fills across sessions |
| **Restore token** | `localStorage` per slug — auto-redeems on page load for instant re-auth |
| **Auto-connect** | `CredentialsCard` renders hidden form POSTing to NAS `/login` via `connect.html` |
| **RFC 8908 banner** | Non-blocking `fetchCaptiveState()` — shows "You're connected" if `captive: false` |
| **Category filtering** | Packages grouped by duration category with filterable pills |
| **Fulfillment modes** | "For This Device" (session) vs "Buy as Voucher" (for a friend) |
| **Multi-gateway chooser** | Shows Paystack/Monnify/OPay tiles when org has multiple enabled providers |
| **Branding** | Site-level `branding` JSON: logo, colors, welcome message, amenities, social links |
| **Polling with retry** | Intent page polls every 2s for 5 minutes; then shows manual "Tap to check again" |

### 5.3 Search Params (MikroTik Variables)

| Param | Source | Usage |
|:---|:---|:---|
| `mac` | `$(mac)` | Device identification, session binding |
| `ip` | `$(ip)` | Hotspot DHCP IP, fallback identification |
| `link-login` | `$(link-login-only)` | NAS login form action URL |
| `link-orig` / `dst` | `$(link-orig)` | Post-login destination redirect |
| `identity` | `$(identity)` | Router identity (display) |
| `server-name` | `$(server-name)` | Hotspot server profile name |

---

## 6. Payment & Access Lifecycle

### 6.1 PaymentIntent State Machine

```mermaid
stateDiagram-v2
    [*] --> awaiting_customer_payment: CreateIntent
    awaiting_customer_payment --> grace_active: StartGrace (bank transfer)
    awaiting_customer_payment --> paid: Webhook/Verify confirms payment
    grace_active --> paid: Webhook arrives during grace
    grace_active --> grace_expired: Grace timer expires
    paid --> fulfillment_pending: Entitlement + outbox created
    fulfillment_pending --> fulfilled: RADIUS provisioned
    awaiting_customer_payment --> expired: Intent TTL expires (1h)
    paid --> refunded: Paystack refund webhook
    paid --> disputed: Paystack dispute webhook
    fulfilled --> refunded: Refund then CoA disconnect
    fulfilled --> disputed: Dispute then CoA disconnect
```

### 6.2 Three Clocks

| Clock | Default | Purpose |
|:---|:---|:---|
| **`grace_access_until`** | `now + 5 min` | Temporary capped-rate internet while awaiting NIBSS bank transfer |
| **`payment_intent_expires_at`** | `now + 1 hour` | Window for Paystack checkout completion |
| **`late_fulfill_until`** | `paid_at + 7 days` | Support recovery window for stuck transactions |

### 6.3 End-to-End Payment Flow (Happy Path)

```mermaid
sequenceDiagram
    participant User as End User
    participant Portal as Gate Portal
    participant API as Syntropy API
    participant PSP as Payment Provider
    participant Worker as Outbox Worker
    participant FR as FreeRADIUS
    participant NAS as MikroTik NAS

    User->>Portal: Select package, enter phone
    Portal->>API: POST /v1/portal/intents
    API->>PSP: Initialize checkout
    PSP-->>API: checkout_url, reference
    API-->>Portal: id, checkout_url, handoff_token
    Portal->>PSP: Redirect to hosted checkout
    User->>PSP: Complete payment
    PSP->>API: Webhook (charge.success)
    API->>API: MarkPaid → create entitlement
    API->>API: INSERT outbox (provision event)
    Worker->>API: Poll outbox
    Worker->>FR: Write radcheck + radreply
    Worker->>API: Update session_bindings
    Worker->>API: entitlement status = active
    
    Note over Portal: Intent return page polls
    Portal->>API: POST /v1/portal/intents/{id}/confirm
    API-->>Portal: status fulfilled, entitlement_id
    Portal->>API: GET hotspot_login
    API-->>Portal: username, password, restore_token
    Portal->>NAS: Auto-POST to connect.html (PAP)
    NAS->>FR: Access-Request
    FR-->>NAS: Access-Accept
    NAS-->>User: Internet access granted
```

### 6.4 Idempotency Guarantees

| Layer | Mechanism |
|:---|:---|
| **Intent creation** | `idempotency_key` on `payment_intents` (unique per org) |
| **Webhook processing** | `ON CONFLICT (paystack_transaction_id) DO NOTHING` on `payments` |
| **Provisioning** | Outbox status check; radcheck existence check before re-provision |
| **Credential reveal** | `credentials_delivered_at` prevents double-reveal |

---

## 7. Voucher Redemption Flow

### 7.1 Flow

```mermaid
sequenceDiagram
    participant User as End User
    participant Portal as Gate Portal
    participant API as Syntropy API
    participant Worker as Outbox Worker
    participant FR as FreeRADIUS
    participant NAS as MikroTik NAS

    User->>Portal: Enter voucher code
    Portal->>API: POST /v1/portal/voucher/redeem
    API->>API: SHA-256(code) matches vouchers.code_hash
    API->>API: Create entitlement (source=voucher)
    API->>API: INSERT outbox (provision event)
    API-->>Portal: entitlement_id, ready false
    
    loop Poll until ready (15 x 1.2s)
        Portal->>API: GET hotspot_login
        alt Not provisioned yet
            API-->>Portal: 404 or no password
        else Provisioned
            API-->>Portal: username, password, restore_token
        end
    end
    
    Portal->>NAS: Auto-POST to connect.html
    NAS->>FR: Access-Request
    FR-->>NAS: Access-Accept
    NAS-->>User: Internet access granted
```

### 7.2 Voucher Security

| Aspect | Implementation |
|:---|:---|
| **Storage** | `SHA-256(code)` stored in `vouchers.code_hash`; plaintext never persisted |
| **Code format** | Configurable length/prefix; grouped display (e.g., `ABCD-EFGH-1234`) |
| **Proof-of-possession** | [`VoucherProofOK()`](file:///Users/adejo/Documents/Syntropy/services/api/internal/radiuswriter/provision.go#L360-L375) validates submitted code against bound entitlement |
| **RADIUS password** | For voucher-source entitlements, the voucher code itself is the RADIUS `Cleartext-Password` |
| **Brute-force protection** | Rate limiter on redeem endpoint (60 req/min per IP) |

---

## 8. RADIUS Provisioning Pipeline

### 8.1 Provisioning Steps (`ProcessProvision`)

Source: [`provision.go`](file:///Users/adejo/Documents/Syntropy/services/api/internal/radiuswriter/provision.go)

```mermaid
flowchart TD
    A[Outbox event: provision] --> B{Entitlement status?}
    B -->|expired/revoked| C[Mark outbox done, skip]
    B -->|active + radcheck exists| D[Already provisioned, mark done]
    B -->|active + no radcheck| E[Re-provision: fall through]
    B -->|pending_fulfillment| E
    
    E --> F["Generate username: e_UUID or p_UUID"]
    F --> G{Source = voucher?}
    G -->|Yes| H[Password = voucher code]
    G -->|No| I[Password = random 16 chars]
    
    H --> J[Write radcheck]
    I --> J
    
    J --> K["Cleartext-Password := password"]
    J --> L["Simultaneous-Use := shared_users"]
    J --> M[Expiration check attribute]
    J --> N["NAS-Identifier == bound NAS"]
    
    K --> O[Write radreply]
    O --> P[Session-Timeout]
    O --> Q["Mikrotik-Rate-Limit"]
    O --> R["Mikrotik-Recv-Limit / Xmit-Limit"]
    O --> S["Acct-Interim-Interval = 120"]
    
    P --> W[Write session_bindings]
    W --> X["UPDATE entitlement status = active"]
    X --> Y[Mark outbox done]
```

### 8.2 RADIUS Attribute Mapping

| Package Field | radcheck Attribute | radreply Attribute |
|:---|:---|:---|
| — | `Cleartext-Password` | — |
| `shared_users` | `Simultaneous-Use` | — |
| `expires_at` | `Expiration` (wall-clock) | — |
| `nas_identifier` | `NAS-Identifier ==` (binding) | — |
| `duration_sec` | — | `Session-Timeout` (remaining) |
| `rate_limit` | — | `Mikrotik-Rate-Limit` |
| `data_bytes` | — | `Mikrotik-Recv-Limit` + `Mikrotik-Xmit-Limit` |
| — | — | `Acct-Interim-Interval = 120` |

### 8.3 Username Convention

| Service Type | Pattern | Example |
|:---|:---|:---|
| Hotspot | `e_{entitlement_uuid_short}` | `e_550e8400` |
| PPPoE | `p_{entitlement_uuid_short}` | `p_550e8400` |

### 8.4 Enforcement Modes

| Mode | Transport | Mechanism |
|:---|:---|:---|
| **R1 RADIUS** (default) | UDP 1812/1813 over WireGuard | FreeRADIUS SQL → radcheck/radreply |
| **S1 Socket** | RouterOS API over WireGuard | Direct RouterOS API provision + radcheck backup |

> Both modes write `radcheck` for credential storage. Socket mode additionally calls the RouterOS API provisioner.

---

## 9. Grace Access (Bank Transfer UX)

Source: [`grace/service.go`](file:///Users/adejo/Documents/Syntropy/services/api/internal/grace/service.go)

### 9.1 Grace Flow

```mermaid
sequenceDiagram
    participant User as End User
    participant Portal as Gate Portal
    participant API as Syntropy API
    participant Worker as Outbox Worker
    participant NAS as MikroTik NAS

    User->>Portal: Select plan, choose bank transfer
    Portal->>API: POST /v1/portal/intents
    API-->>Portal: checkout_url (Paystack VA page)
    
    Note over User: User initiates bank transfer
    
    User->>Portal: POST grace
    Portal->>API: mac_address, client_ip, phone
    
    API->>API: Verify grace_policy.enabled = true
    API->>API: Check rate limits (MAC/IP/phone)
    API->>API: Create grace entitlement (5 min, capped rate)
    API->>API: INSERT outbox provision with grace_rate_limit
    API-->>Portal: grace_active, grace_access_until
    
    Worker->>NAS: Provision with reduced speed 256k/256k
    NAS-->>User: Limited internet access (5 min)
    
    Note over API: NIBSS webhook arrives
    API->>API: MarkPaid → revoke grace entitlement
    API->>API: Create full entitlement
    Worker->>NAS: CoA disconnect grace session
    Worker->>NAS: Provision full-speed session
    NAS-->>User: Full-speed internet access
```

### 9.2 Grace Policy (Organization-Level)

```json
{
  "enabled": true,
  "max_duration_sec": 300,
  "grace_grants_per_mac_per_hour": 3,
  "grace_grants_per_ip_per_hour": 5,
  "grace_grants_per_phone_per_day": 10,
  "grace_rate_limit": "256k/256k"
}
```

### 9.3 Grace Anti-Abuse Measures

| Control | Default | Purpose |
|:---|:---|:---|
| Per-MAC rate limit | 3/hour | Prevents same device farming grace |
| Per-IP rate limit | 5/hour | Prevents NAT-shared abuse |
| Per-phone rate limit | 10/day | Prevents phone number cycling |
| One-time flag | `grace_consumed = true` | One grace per intent, no replays |
| Capped speed | `256k/256k` | Prevents free high-speed abuse |
| Short TTL | 5 min (300s) | Minimal exposure window |

---

## 10. Session Restore & MAC Roaming

Source: [`restore/service.go`](file:///Users/adejo/Documents/Syntropy/services/api/internal/restore/service.go)

### 10.1 Problem

iOS 14+ and Android 10+ randomize MAC addresses per network. A user who paid, then disconnects and reconnects, gets a new MAC — their session binding no longer matches.

### 10.2 Solution: Restore Tokens

```mermaid
sequenceDiagram
    participant User as End User
    participant Portal as Gate Portal
    participant API as Syntropy API

    Note over API: On fulfillment, issue restore token
    API->>Portal: restore_token
    Portal->>Portal: localStorage.setItem restore token
    
    Note over User: Later: device reconnects with new MAC
    User->>Portal: Opens portal splash redirect
    Portal->>Portal: token = localStorage.getItem
    Portal->>API: POST /v1/portal/restore with token and mac_address
    API->>API: SHA-256 token match
    API->>API: Verify active, not expired, quota OK
    API->>API: UPDATE session_bindings.mac_address (new MAC)
    API-->>Portal: entitlement_id, hotspot_login credentials
    Portal->>NAS: Auto-POST connect.html
    NAS-->>User: Session restored
```

### 10.3 Restore Security

| Aspect | Implementation |
|:---|:---|
| Token generation | 24 bytes from `crypto/rand`, base64url-encoded |
| Storage | `SHA-256(token)` in `entitlements.restore_token_hash` |
| Validity | Only `active` or `grace` status, unexpired, quota not exhausted |
| MAC rebind | Updates `session_bindings.mac_address` on redeem |
| Password rotate | Payment-source hotspot sessions can rotate RADIUS password via `/v1/portal/restore/rotate` |

---

## 11. MikroTik NAS HTML Directory

Source: [`fleet/hotspot_login.go`](file:///Users/adejo/Documents/Syntropy/services/api/internal/fleet/hotspot_login.go)

### 11.1 login.html — Splash Redirect

The splash page that MikroTik serves when intercepting an unauthenticated HTTP request. It performs:

1. **JavaScript redirect** (immediate): Encodes MikroTik `$(vars)` into Gate portal query params
2. **Meta-refresh fallback** (1s): For CNA mini-browsers without JS
3. **Manual "Continue" link**: For feature phones / old CNAs
4. **WISPr XML block**: In an HTML comment for legacy WISPr clients

> [!IMPORTANT]
> - No `$(if ...)` conditionals in `<head>` — nested hotspot conditionals caused CNAs to see two meta-refresh targets
> - HTTP-PAP only — CHAP variables intentionally omitted
> - MikroTik `-esc` variants used in no-JS paths (already URL-encoded)

### 11.2 connect.html — PAP Credential Submit

Auto-submits a hidden HTML form with `username` + `password` + `dst` to the NAS `/login` endpoint. Key behaviors:

- `onload="synConnect()"` — fires immediately
- Reads credentials from query params (`?username=X&password=Y`)
- Sanitizes `?dst=` to avoid redirect loops (filters `/login`, `/status`, `/logout`, `connect.html`)
- Falls back to Google connectivity check URL if destination is invalid
- Shows visible error "Go back to the portal" if credentials are missing (**Bug #2 fix**)

### 11.3 alogin.html — Post-Accept

Shown after `Access-Accept`. Key decisions:
- **No `popup=`** — CNA mini-browsers block `window.open`
- 3-second delay then redirects to `$(link-redirect)`
- Filters portal paths from redirect target to prevent CNA parking on walled garden (**Bug #4 fix**)

### 11.4 error.html — Access-Reject

Static error display. **No meta-refresh to Gate** — that caused infinite "session restored" loops.

---

## 12. Walled Garden & Network Prerequisites

### 12.1 Required Walled Garden Entries

```
# Portal & API (always required)
gate.syntropy.io          # or custom portal domain
api.syntropy.io           # API endpoint

# Paystack
paystack.com
*.paystack.com
*.paystack.co
checkout.paystack.com
api.paystack.co
js.paystack.co

# Monnify (if enabled)
*.monnify.com
sdk.monnify.com

# OPay (if enabled)
*.opayweb.com

# Nigerian Interbank (bank transfer)
*.interswitchng.com
*.flutterwave.com
*.remita.net
```

### 12.2 Captive Probe Hosts — DO NOT Whitelist

> [!CAUTION]
> These must be **INTERCEPTED**, not whitelisted. Allowing them makes the phone skip the splash entirely. HTTP interception of these probes **is** the discovery mechanism.

```
captive.apple.com
connectivitycheck.gstatic.com
www.msftconnecttest.com
connectivity-check.ubuntu.com
```

### 12.3 Network Stack Requirements

| Component | Requirement |
|:---|:---|
| MikroTik RouterOS | v6.48+ (hotspot) or v7.x (preferred) |
| RADIUS client | Points to FreeRADIUS over WireGuard |
| Hotspot profile | `login-by = http-pap`, `html-directory = hotspot` |
| WireGuard tunnel | Reverse tunnel with `persistent-keepalive = 25s` |
| DNS | Local DNS resolution for portal domain |

---

## 13. Multi-Provider Payment Gateway

Source: [`gateway/gateway.go`](file:///Users/adejo/Documents/Syntropy/services/api/internal/gateway/gateway.go)

### 13.1 Gateway Abstraction

```go
type Gateway interface {
    Provider() string
    Initialize(ctx, creds, req) (InitResult, error)
    Verify(ctx, creds, providerRef) (VerifyResult, error)
    ParseWebhook(ctx, creds, headers, body) (WebhookEvent, error)
}
```

### 13.2 Supported Providers

| Provider | Channels | Webhook | Status |
|:---|:---|:---|:---|
| **Paystack** | Card, USSD, Bank Transfer, Apple Pay, QR | `charge.success` HMAC-SHA512 | Production |
| **Monnify** | Bank Transfer, Card, USSD | Transaction hash verify | Production |
| **OPay** | Card, Bank Transfer, USSD | Callback URL verify | Production |

### 13.3 BYOK (Bring Your Own Key)

Each organization stores their own payment provider credentials:
- **Public key** — used client-side for inline checkout
- **Secret key** — KMS envelope-encrypted at rest; decrypted per-request
- **Webhook path token** — unique per-org webhook URL for signature verification

### 13.4 Provider Selection Logic

```
1. If request specifies `provider`, use that
2. Else, query org's enabled providers → use first enabled
3. Else, fallback to "paystack"
4. Validate provider ∈ {paystack, monnify, opay}
```

---

## 14. Security Model

### 14.1 API Rate Limiting

| Endpoint Pattern | Limit | Key |
|:---|:---|:---|
| `GET /v1/captive/{slug}` | 60/min | `RemoteAddr + slug` |
| `GET /v1/portal/{slug}/packages` | 60/min | `RemoteAddr + slug` |
| `GET /v1/portal/{slug}/payment-methods` | 60/min | `RemoteAddr + slug` |
| `POST /v1/portal/intents` | 60/min | `RemoteAddr` |
| `POST /v1/portal/intents/{id}/confirm` | 60/min | `RemoteAddr` |

Implementation: In-memory sliding-window rate limiter with eviction of empty keys (**Bug #8 fix**).

### 14.2 Handoff Token Security

The **handoff token** prevents unauthorized credential reveal on the intent return page:

1. On `CreateIntent`: generate 32-byte random token → SHA-256 hash stored in DB
2. Token returned once to the creating browser
3. On `GetIntent`/`ConfirmIntent`: presented via `X-Handoff-Token` header or `?handoff=` query
4. Constant-time comparison (`crypto/hmac.Equal`) prevents timing attacks
5. Voucher codes are only revealed to handoff-validated requests

### 14.3 MAC Input Sanitization

- [`normalizeMAC()`](file:///Users/adejo/Documents/Syntropy/services/api/internal/portal/captive.go#L316-L342) accepts `AA:BB:CC:DD:EE:FF`, `AA-BB-CC-DD-EE-FF` (RouterOS), or bare hex
- Output is always lowercase colon form (`aa:bb:cc:dd:ee:ff`)
- **Error messages never echo raw input** — prevents MAC address enumeration
- Malformed MACs are rejected before any store lookup

### 14.4 Link-Login Validation

- [`AllowedHotspotLogin()`](file:///Users/adejo/Documents/Syntropy/services/api/internal/payments/helpers.go#L65-L91) restricts NAS login URLs to:
  - `login.hotspot` / `hotspot.local` (static defaults)
  - Admin-configured `hotspot_dns_name` / `hotspot_login_base_url` hosts
  - Private/loopback IPv4 addresses only
- Prevents arbitrary-origin PAP form POST via crafted portal links

### 14.5 Destination URL Sanitization

- `safeDestination()` only passes `http://` or `https://` absolute URLs
- One round of percent-decode covers MikroTik `$(link-orig-esc)` encoding
- Blocks exotic schemes (`javascript:`, `data:`, etc.)

### 14.6 NAS Credential Binding

- `NAS-Identifier` radcheck attribute binds RADIUS credentials to a specific NAS
- A stolen password cannot auth on another org's router
- `Simultaneous-Use` limits concurrent sessions per credential

---

## 15. Data Model (Core Entities)

### 15.1 Entity Relationship

```mermaid
erDiagram
    Organization ||--o{ Site : has
    Site ||--o{ Router : has
    Organization ||--o{ Package : sells
    Organization ||--o{ PaymentIntent : receives
    PaymentIntent ||--o| Entitlement : creates
    PaymentIntent }o--|| Router : targets
    PaymentIntent }o--|| Package : snapshots
    Entitlement ||--|| SessionBinding : binds
    Entitlement }o--|| Router : on
    Organization ||--o{ Voucher : issues
    Voucher |o--o| Entitlement : redeems
    Organization ||--o{ Agent : employs
    Agent ||--o{ WalletLedger : transacts
```

### 15.2 Key Tables

| Table | Primary Key | Purpose |
|:---|:---|:---|
| `organizations` | `id UUID` | Tenant root |
| `sites` | `id UUID` | Physical location grouping |
| `routers` | `id UUID` | MikroTik NAS device |
| `packages` | `id UUID` | Service plan definitions |
| `payment_intents` | `id UUID` | Checkout lifecycle |
| `payments` | `id UUID` | Confirmed payment records |
| `entitlements` | `id UUID` | Access rights (hotspot/PPPoE) |
| `session_bindings` | `entitlement_id UUID` | RADIUS username + MAC binding |
| `vouchers` | `id UUID` | Prepaid access codes |
| `radcheck` | `(username, attribute)` | FreeRADIUS authentication |
| `radreply` | `(username, attribute)` | FreeRADIUS authorization |
| `outbox` | `id UUID` | Transactional event queue |
| `grace_grants` | `id UUID` | Grace access audit log |

### 15.3 Entitlement Status Values

| Status | Meaning |
|:---|:---|
| `pending_fulfillment` | Created, awaiting RADIUS provision |
| `active` | Provisioned, currently usable |
| `grace` | Grace-period temporary access |
| `expired` | Time or quota exhausted |
| `revoked` | Manually or automatically revoked (refund/dispute) |

---

## 16. API Contract Summary

### 16.1 Public Portal Endpoints (No Auth Required)

| Method | Path | Purpose |
|:---|:---|:---|
| `GET` | `/v1/captive/{routerSlug}` | RFC 8908 captive state document |
| `GET` | `/v1/portal/{routerSlug}/session/stats` | Live user session stats (data quota, countdown, live bandwidth) |
| `GET` | `/v1/portal/{routerSlug}/packages` | List purchasable packages + branding |
| `GET` | `/v1/portal/{routerSlug}/payment-methods` | List enabled payment providers |
| `POST` | `/v1/portal/intents` | Create payment intent (checkout) |
| `GET` | `/v1/portal/intents/{intentId}` | Poll intent status |
| `POST` | `/v1/portal/intents/{intentId}/confirm` | Verify & fulfill intent |
| `POST` | `/v1/portal/intents/{intentId}/grace` | Start grace access (bank transfer) |
| `POST` | `/v1/portal/voucher/redeem` | Redeem voucher code |
| `GET` | `/v1/portal/entitlements/{id}/hotspot_login` | Reveal RADIUS credentials |
| `GET` | `/v1/portal/pppoe/credentials/{id}` | Reveal PPPoE credentials |
| `POST` | `/v1/portal/restore` | Restore session via token |
| `POST` | `/v1/portal/restore/rotate` | Rotate RADIUS password |

### 16.2 Key Request/Response Shapes

**Create Intent Request:**
```json
{
  "package_id": "uuid",
  "router_slug": "lab-gate",
  "provider": "paystack",
  "phone": "08012345678",
  "mac_address": "AA:BB:CC:DD:EE:FF",
  "client_ip": "10.10.0.42",
  "link_login": "http://10.10.0.1/login",
  "dst": "https://google.com",
  "fulfillment": "session"
}
```

**Create Intent Response:**
```json
{
  "id": "uuid",
  "status": "awaiting_customer_payment",
  "amount_kobo": 50000,
  "currency": "NGN",
  "provider": "paystack",
  "checkout_url": "https://checkout.paystack.com/xxx",
  "public_key": "pk_live_xxx",
  "handoff_token": "base64url...",
  "fulfillment": "session",
  "payment_intent_expires_at": "2026-08-26T16:00:00Z"
}
```

**Hotspot Login Reveal Response:**
```json
{
  "hotspot_login": {
    "username": "e_550e8400",
    "password": "xK9mP2qR"
  },
  "restore_token": "base64url..."
}
```

---

## 17. Branding & White-Label Customization

### 17.1 Site Branding JSON Schema

Stored per-site in `sites.branding` (JSONB):

| Key | Type | Purpose |
|:---|:---|:---|
| `logo_url` | string | Portal header logo |
| `banner_url` | string | Hero banner image |
| `background_url` | string | Full-page background |
| `primary_color` / `accent_color` | hex string | UI accent color |
| `welcome_message` | string | Main heading text |
| `tagline` | string | Subtitle text |
| `announcement_banner` | string | Alert/promo banner |
| `amenities` | string[] | Feature badges (e.g., "Free Parking", "24/7 Support") |
| `location_note` | string | Venue location hint |
| `support_phone` | string | Attendant phone number |
| `support_whatsapp` | string | WhatsApp contact |
| `facebook_url`, `instagram_url`, etc. | string | Social links |
| `show_logo` | boolean | Toggle logo visibility |
| `show_ndpa_badge` | boolean | NDPR privacy badge |
| `default_tab` | string | "plans" or "voucher" default view |
| `show_plans` | boolean | Hide buy-plan tab (voucher-only mode) |

### 17.2 URL Sanitization

All branding URLs pass through [`sanitizeBrandingJSON()`](file:///Users/adejo/Documents/Syntropy/services/api/internal/fleet/branding.go):
- Validates against `privacy.SanitizePublicURL()`
- Public media CDN URLs are allowed directly
- Invalid/malicious URLs are nullified

---

## 18. Operational Requirements

### 18.1 Outbox Worker

| Event Type | Action |
|:---|:---|
| `provision` | Write radcheck/radreply, create session binding, activate entitlement |
| `coa_disconnect` | Send RADIUS CoA Disconnect-Request to NAS |
| `send_sms` | Dispatch SMS via Termii |
| `verify_and_fulfill` | Verify webhook payment, then MarkPaid |

Worker characteristics:
- Poll-based with `status = 'pending'` + `next_attempt_at <= NOW()`
- Exponential backoff on failure (`attempts` counter, `next_attempt_at` advance)
- Dead-letter after configurable max attempts
- Idempotent: re-running a `provision` event is safe

### 18.2 Grace Sweeper

Periodic job that:
1. Finds intents with `status = 'grace_active'` and `grace_access_until < NOW()`
2. Updates intent to `grace_expired`
3. Revokes associated grace entitlements
4. Enqueues `coa_disconnect` outbox events

### 18.3 Session Accounting Sync

- FreeRADIUS sends Acct-Interim-Update every 120 seconds
- `acctsync` processes packets to update `entitlements.bytes_used`
- `QuotaExhausted()` triggers automatic revocation when `bytes_used >= bytes_limit`

### 18.4 Monitoring Endpoints

| Endpoint | Purpose |
|:---|:---|
| `/healthz` | Liveness probe (API + DB connectivity) |
| `outbox.status = 'pending'` count | Queue depth metric |
| `radacct` active sessions | Concurrent user gauge |

---

## 19. Sequence Diagrams

### 19.1 Complete Voucher → Connected Flow

```
User          Portal         API           Worker        RADIUS        NAS
 │              │              │              │             │            │
 │─ enter code ─▶              │              │             │            │
 │              │─ POST redeem ▶              │             │            │
 │              │              │─ hash+match ─│             │            │
 │              │              │─ create ent ─│             │            │
 │              │              │─ outbox ─────│             │            │
 │              │◀─ {ent_id} ──│              │             │            │
 │              │              │              │             │            │
 │              │─ poll login ─▶              │             │            │
 │              │◀─ not ready ─│              │             │            │
 │              │              │              │─ process ──▶│            │
 │              │              │              │─ radcheck ─▶│            │
 │              │              │              │─ radreply ─▶│            │
 │              │              │              │─ binding ──▶│            │
 │              │─ poll login ─▶              │             │            │
 │              │◀─ {u,p,tok} ─│              │             │            │
 │              │                                           │            │
 │              │──────── auto-POST connect.html ──────────▶│            │
 │              │                                           │─ Auth-Req─▶│
 │              │                                           │◀─ Accept ──│
 │◀─── internet ────────────────────────────────────────────│            │
```

### 19.2 MAC Roaming Recovery

```
User          Portal         API
 │              │              │
 │─ open portal ▶              │
 │              │─ read localStorage restore token ──────│
 │              │─ POST /restore {token, new_mac} ──────▶│
 │              │              │─ hash match ─│
 │              │              │─ verify active/unexpired │
 │              │              │─ rebind MAC ─│
 │              │◀─ {username, password} ────────────────│
 │              │─ auto-connect ───────────────────────▶ NAS
 │◀─── internet ──────────────────────────────────────── NAS
```

---

## 20. Known Edge Cases & Mitigations

### 20.1 Documented Bug Fixes

| Bug # | Issue | Mitigation |
|:---|:---|:---|
| **#2** | `connect.html` silently failed with empty credentials | Added visible error: "Go back to the portal and tap Connect again" |
| **#4** | `alogin.html` redirect parked CNA on walled-garden portal path | Added path filter: skip `/p/`, `/login`, `/status`, `/logout`, `connect.html` |
| **#7** | Active entitlement with wiped radcheck → Access-Reject | Verify radcheck existence before short-circuiting; re-provision if missing |
| **#8** | Rate limiter unbounded map growth | Evict empty keys after window expiry |
| **#9** | 120s polling timeout stranded slow-provision users | Extended to 300s; added manual "Tap to check again" button |

### 20.2 Edge Cases

| Scenario | Handling |
|:---|:---|
| **Double webhook** | `ON CONFLICT DO NOTHING` on `payments.paystack_transaction_id` |
| **Webhook before confirm** | `MarkPaid` is idempotent; both paths converge |
| **MAC randomization** | Restore token rebinds MAC; entitlement UUID is canonical identity |
| **Underpay** | `AcceptPaidAmount()` rejects if provider reports less than snapshot price |
| **CNA without JavaScript** | `<meta http-equiv="refresh">` fallback in login.html |
| **Private IP portal** | `NormalizePortalBase()` uses `http://` for raw IPs (CNA rejects self-signed HTTPS) |
| **Blocked customer** | `customers.IsBlocked()` check before intent creation |
| **Quota exhaustion** | `acctsync.QuotaExhausted()` → automatic session termination |
| **Tunnel loss** | NAS-local `Session-Timeout` enforces expiration independently |
| **Refund/dispute** | `RevokeByReference()` → revoke entitlements + CoA disconnect + void unused voucher |
| **Grace → paid upgrade** | Grace entitlements revoked + CoA'd; full entitlement created atomically |

---

*Document derived from exhaustive codebase analysis of Syntropy v4.1.0. For source details, follow the file links throughout this document.*
