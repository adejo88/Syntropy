# Syntropy System Redesign (v4.1.0-COMPLETE)
## Enterprise Nigerian WiFi & WISP Broadband Monetization Platform

**Date:** 2026-08-03  
**Status:** DESIGN DRAFT — Comprehensive Engineering Authority Document  
**Supersedes:** All previous PRDs and drafts as the sole engineering source of truth  

---

## 1. Document Control & Metadata

| Field | Value |
| :--- | :--- |
| **Product Name** | **Syntropy** — Nigerian WiFi & WISP Broadband Monetization Platform |
| **Version** | `4.1.0-REDESIGN` |
| **Primary Market** | Nigeria (WISPs, Estates, Campuses, Cybercafés, Hotels, Transport Hubs) |
| **Deployment Modes** | (A) Multi-tenant Cloud SaaS, (B) Single-tenant Self-Host |
| **Money Rail** | Paystack **BYOK** (tenant-owned keys), NGN Integer **Kobo** (`int64`) |
| **Control Plane** | Go (Golang 1.22+) Services + PostgreSQL 16 + FreeRADIUS (SQL) |
| **Data Plane** | MikroTik RouterOS Hotspot + PPPoE (+ optional simple socket mode for micro sites) |
| **Edge Reachability**| WireGuard Reverse Tunnels (`persistent-keepalive = 25s`) for CGNAT networks |
| **Comms Engine** | Termii DND SMS + WhatsApp Business API + Telegram Bot Gateway |

---

## 2. Key Architectural Decisions Matrix

| # | Decision | Choice | Technical Rationale |
| :--- | :--- | :--- | :--- |
| **KD-1** | Tenancy Root | **Organization** owns sites, routers, packages, agents, Paystack keys | Allows multi-site WISP management, RBAC, and centralized accounting. |
| **KD-2** | Payment Multi-Tenancy | **Pure BYOK** (tenant-owned Paystack secret/public keys) | WISP operators manage settlement & KYC; Syntropy avoids holding customer funds. |
| **KD-3** | Access Identity | **Entitlement** (server UUID) + optional phone; MAC is session binding | Ensures access survives iOS/Android randomized MAC addresses. |
| **KD-4** | Enforcement Plane | **RADIUS-first** (FreeRADIUS SQL); RouterOS API secondary | Handles `Session-Timeout`, rate/byte limits, and CoA/DM; scales to 10,000+ QPS. |
| **KD-5** | Payment→Access Saga | **Saga + Transactional Outbox**; Webhooks ACK first | Handles Paystack at-least-once deliveries; prevents double-grant retry storms. |
| **KD-6** | Bank Transfer UX | **Three Clocks**: Grace Access (5m), Intent Expiry (1h), Late Fulfill (7d) | Solves delayed NIBSS transfer webhooks while preventing free-bandwidth fraud. |
| **KD-7** | Grace Access Grant | Only after **PaymentIntent created**; rate-limited; short Session-Timeout | Stops unauthenticated "free internet" button spam on captive portals. |
| **KD-8** | Monetary Precision | **int64 Kobo** everywhere; price snapshot on intent | Eliminates floating-point rounding bugs; mid-flight price edits remain safe. |
| **KD-9** | Secret Protection | **KMS Envelope Encryption** for Paystack secret + router credentials | Database dumps cannot expose live secret keys or router credentials. |
| **KD-10**| Agent Wallet Engine | **Atomic Balance Check + Double-Entry Ledger** | Single-query balance deductions prevent negative balance overdraft exploits. |
| **KD-11**| Dual Service Plane | **Hotspot (WiFi) + PPPoE (Broadband)** | WISPs sell both transient hotspot access and monthly fixed wireless/fiber broadband. |
| **KD-12**| Voucher Account Refill| **Direct Entitlement OR Account Top-up Code** | Vouchers can create a new entitlement OR extend an existing active user's plan. |
| **KD-13**| Operating P&L Ledger | **Double-Entry Expense Ledger** | Tracks ISP operating expenses (bandwidth transit, tower rent, diesel) vs gross revenue. |
| **KD-14**| Comms Engine | **Multi-Channel**: Termii DND SMS + WhatsApp API + Telegram Bot | Multi-channel delivery of receipts, expiry alerts, and real-time admin notifications. |
| **KD-15**| Printing Options | **Web Bluetooth ESC/POS + A4 PDF Grids** | Bluetooth 58mm/80mm thermal receipts for mobile agents; A4 sheets for cybercafés. |
| **KD-16**| Offline Resilience | NAS enforces absolute `Session-Timeout` locally | Tunnel loss never erases paid user expiration limits on the router. |
| **KD-17**| HTTP Framework | **Chi** (stdlib-compatible HTTP router) | Lightweight, idiomatic Go routing without third-party framework lock-in. |

---

## 3. Goals & Non-Goals

### 3.1 Primary Product Goals
1. **Self-Service Paystack Onboarding**: Instant internet access in seconds for Card/USSD/Apple Pay; controlled 5-minute grace for NIBSS bank transfer.
2. **Dual Service Support**: Support both **Hotspot (WiFi)** for transient users and **PPPoE (Broadband)** for monthly home/office subscribers.
3. **Robust Reseller Channel**: Kiosk agents with prepaid Naira wallets, batch voucher generation, Web Bluetooth thermal receipt printing, and PDF grid export.
4. **CGNAT Traversal**: Multi-site WISP fleet management behind CGNAT (MTN 5G, Airtel 5G, Spectranet, Starlink, FiberOne) using WireGuard reverse tunnels.
5. **Zero Monetary Leakage**: Double-entry ledger, integer Kobo math, idempotent webhook processing, and atomic wallet deductions.
6. **Multi-Channel Notifications**: Automated receipt, expiry warning, and voucher dispatches via Termii DND SMS, WhatsApp API, and Telegram Bot.
7. **Session Resilience**: Hashed restore tokens allowing users to recover access across MAC randomization or browser crashes.

### 3.2 Non-Goals (Phase 1)
- Becoming a payment aggregator or holding customer funds (handled via Paystack BYOK).
- Full ISP TR-069 ACS management or field-worker ticketing software.
- WPA3-Enterprise campus 802.1X NAC (planned for future enterprise phase).

---

## 4. Target User Personas

| Persona | Primary Goal & Outcome |
| :--- | :--- |
| **Chidi** *(End User)* | Connects to WiFi → selects package → pays NGN 500 via Paystack → gets instant 5-min grace pass → gains full access. If MAC changes, restores session via SMS/WhatsApp link. |
| **Alhaji Usman** *(WISP Owner)* | Inputs Paystack keys in dashboard, monitors multi-site revenue, views P&L reports (revenue vs. bandwidth transit costs), and controls staff access. |
| **Funke** *(POS Kiosk Agent)* | Debits prepaid Naira wallet → generates voucher batch → prints 58mm thermal Bluetooth receipt or exports A4 PDF sheet for cash buyers. |
| **Tunde** *(Network SysAdmin)* | Auto-provisions routers via `.rsc` CLI scripts, configures RADIUS AAA, sets burstable speed queues, and monitors WireGuard CGNAT tunnels. |

---

## 5. System Architecture & Topology

### 5.1 Logical Component Diagram

```
┌────────────────────────────────────────────────────────────────────────────────────────┐
│ Captive Portal (HTTPS)     Admin/Agent PWA          Thermal/PDF/WhatsApp Print        │
└─────────────┬───────────────────────┬───────────────────────────────────┬──────────────┘
              │ REST / WS             │                                   │
┌─────────────▼───────────────────────▼───────────────────────────────────▼──────────────┐
│                                   Syntropy API (Go)                                     │
│  Portal │ Payments │ Entitlements │ Agents │ Fleet │ Webhooks │ Comms Gateway │ Admin    │
└───┬─────────────┬─────────────┬───────────────┬─────────────────────────┬──────────────┘
    │             │             │               │                         │
    ▼             ▼             ▼               ▼                         ▼
 PostgreSQL   Outbox workers  FreeRADIUS     Secrets (KMS)       Comms Gateways
 (app schema, (provision,     (Hotspot &     Envelope DEKs       • Termii (DND SMS)
  expense)     SMS, WhatsApp)  PPPoE SQL)                        • WhatsApp API
    │                               │                            • Telegram Bot
    │                               │ RADIUS 1812/1813 + DM/CoA 1700
    │                               ▼
    │                     ┌─────────────────────┐
    └──── tunnel mgmt ───►│ WireGuard hub       │
                          │ (cloud)             │
                          └──────────┬──────────┘
                                     │ reverse WG + keepalive
                          ┌──────────▼──────────┐
                          │ MikroTik NAS fleet  │
                          │ Hotspot + PPPoE +   │
                          │ RADIUS + incoming   │
                          └─────────────────────┘

External: Paystack (per-tenant keys) · Termii (SMS) · WhatsApp API · Telegram Bot
```

### 5.2 Deployment Modes

| Mode | AAA Protocol | Fulfillment Mechanism | Services Supported | Use Case |
| :--- | :--- | :--- | :--- | :--- |
| **R1 RADIUS** *(Default)* | FreeRADIUS + PostgreSQL | Write `radcheck`/`radreply`; issue CoA/DM | Hotspot & PPPoE | High-traffic sites (≥1 busy router, campuses, estates). |
| **S1 Socket** *(Micro)* | RouterOS API over WG | Create `/ip/hotspot/user` or `/ip/hotspot/ip-binding` | Hotspot & PPPoE | Low-end single routers (<50 concurrent users). |

---

## 6. Domain Model & Core Entities

### 6.1 Entity Hierarchy & Aggregates

```
Organization (Tenant Root)
  ├── members (user, role: owner | admin | cashier | viewer)
  ├── paystack_credential (encrypted secret, public key, webhook token)
  ├── comms_config (Termii key, WhatsApp API token, Telegram Bot token)
  ├── sites[]
  │     └── routers[] (wg peer, nas_secret, enforcement_mode: radius | socket)
  ├── packages[] (service_type: hotspot | pppoe, price_kobo, duration_sec, data_bytes, rate_limit)
  ├── agents[] (wallet_balance_kobo, commission_rate)
  ├── payment_intents[]
  ├── entitlements[] (hotspot | pppoe)
  ├── vouchers[] (direct entitlement OR account top-up)
  ├── wallet_ledger[] / payment_ledger[]
  └── expense_ledger[] (bandwidth transit, tower rent, diesel, hardware)
```

---

## 7. Payment & Access Saga Specification

### 7.1 PaymentIntent Lifecycle State Machine

```
created
  → checkout_opened
  → awaiting_customer_payment
  → grace_active          (Bank Transfer path: 5m temporary access)
  → paid                  (charge.success verified via HMAC-SHA512)
  → fulfillment_pending
  → fulfilled             (Network access granted / RADIUS attributes written)
  → grace_expired         (Grace timer ended; access revoked, still awaiting payment)
  → payment_rejected      (bank.transfer.rejected / verification failed)
  → expired               (Passed VA expiration window, never paid)
  → refunded
  → disputed
```

### 7.2 Three Clocks Specification

| Clock Name | Default Window | Operational Purpose |
| :--- | :--- | :--- |
| `grace_access_until` | `now + 5 minutes` | Temporary internet window granted while waiting for Paystack NIBSS transfer webhooks. |
| `payment_intent_expires_at` | `now + 1 hour` | Window during which a Paystack virtual account transfer will fulfill automatically. |
| `late_fulfill_until` | `paid_at + 7 days` | Window allowing support tools to retry manual fulfillment for stuck transactions. |

---

## 8. Network AAA & Service Planes (Hotspot & PPPoE)

### 8.1 RADIUS Attribute Mapping

| Service Type | Package Parameter | RADIUS Attribute Output |
| :--- | :--- | :--- |
| **Hotspot** | `duration_sec` | `Session-Timeout` (recomputed remaining wall-clock seconds) |
| **Hotspot** | `rate_limit` | `Mikrotik-Rate-Limit` (e.g., `2M/5M 3M/8M 1M/2M 15/15 8 1M/1M`) |
| **Hotspot** | `data_bytes` | `Mikrotik-Recv-Limit` / `Mikrotik-Xmit-Limit` (+ Gigawords) |
| **PPPoE** | `framed_ip` | `Framed-IP-Address` (static IP) or `Framed-Pool` (dynamic IP pool) |
| **PPPoE** | `service` | `Framed-Protocol = PPP`, `Service-Type = Framed-User` |
| **Both** | `interim` | `Acct-Interim-Interval = 120` (2 minutes) |

### 8.2 Walled Garden Domain Whitelist

The system shall add the following whitelisted domains to RouterOS Walled Garden (`/ip/hotspot/walled-garden`):

```
# Captive Portal & API
gate.syntropy.io
api.syntropy.io

# Paystack API & Payment Gateway Endpoints
paystack.com
*.paystack.com
*.paystack.co
checkout.paystack.com
api.paystack.co
js.paystack.co

# Nigerian Interbank Rails & Bank APIs
*.interswitchng.com
*.flutterwave.com
*.remita.net
```

OS captive-probe hosts (`captive.apple.com`, `connectivitycheck.gstatic.com`,
`www.msftconnecttest.com`, …) must **not** be walled-garden. Allowing them
makes the phone skip the splash. HTTP intercept of those probes **is** discovery.

---

## 9. Complete Production PostgreSQL 16 DDL Schema

```sql
-- Enable Extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- 1. Organizations
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    grace_policy JSONB NOT NULL DEFAULT '{"max_duration_sec": 300, "enabled": true}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. Paystack Credentials (BYOK KMS Envelope Encryption)
CREATE TABLE paystack_credentials (
    org_id UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    public_key TEXT NOT NULL,
    secret_ciphertext BYTEA NOT NULL,
    secret_dek_wrapped BYTEA NOT NULL,
    kms_key_id TEXT NOT NULL,
    key_version INT NOT NULL,
    webhook_path_token TEXT UNIQUE NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. Communication Credentials (SMS / WhatsApp / Telegram)
CREATE TABLE comms_credentials (
    org_id UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    termii_api_key_ciphertext BYTEA,
    termii_sender_id TEXT,
    whatsapp_api_url TEXT,
    whatsapp_token_ciphertext BYTEA,
    telegram_bot_token_ciphertext BYTEA,
    telegram_chat_id TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4. Sites & Routers (NAS Fleet)
CREATE TABLE sites (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    UNIQUE (org_id, name)
);

CREATE TABLE routers (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    enforcement_mode TEXT NOT NULL DEFAULT 'radius', -- 'radius' | 'socket'
    wg_public_key TEXT,
    wg_allowed_ip INET,
    nas_identifier TEXT,
    radius_secret_ciphertext BYTEA,
    api_user_ciphertext BYTEA,
    api_pass_ciphertext BYTEA,
    status TEXT NOT NULL DEFAULT 'online',
    last_handshake_at TIMESTAMPTZ,
    UNIQUE (org_id, name)
);

-- 5. Packages (Hotspot & PPPoE Support)
CREATE TABLE packages (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    service_type TEXT NOT NULL DEFAULT 'hotspot', -- 'hotspot' | 'pppoe'
    price_kobo BIGINT NOT NULL CHECK (price_kobo >= 5000),
    duration_sec INT NOT NULL CHECK (duration_sec > 0),
    data_bytes BIGINT, -- NULL = unlimited data
    rate_limit TEXT NOT NULL, -- Mikrotik format e.g. "2M/5M"
    shared_users INT NOT NULL DEFAULT 1,
    active BOOLEAN NOT NULL DEFAULT true,
    UNIQUE (org_id, name, service_type)
);

-- 6. Payment Intents & Payments
CREATE TABLE payment_intents (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id UUID NOT NULL REFERENCES routers(id),
    package_id UUID NOT NULL REFERENCES packages(id),
    amount_kobo BIGINT NOT NULL,
    currency CHAR(3) NOT NULL DEFAULT 'NGN',
    package_snapshot JSONB NOT NULL,
    phone TEXT,
    email TEXT,
    mac_address MACADDR,
    client_ip INET,
    paystack_reference TEXT UNIQUE NOT NULL,
    status TEXT NOT NULL,
    channel TEXT,
    va_account_number TEXT,
    va_bank TEXT,
    va_expires_at TIMESTAMPTZ,
    grace_access_until TIMESTAMPTZ,
    grace_consumed BOOLEAN NOT NULL DEFAULT false,
    payment_intent_expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    intent_id UUID NOT NULL REFERENCES payment_intents(id),
    paystack_reference TEXT UNIQUE NOT NULL,
    paystack_transaction_id NUMERIC(20,0) UNIQUE NOT NULL,
    amount_kobo BIGINT NOT NULL,
    channel TEXT,
    paid_at TIMESTAMPTZ,
    raw_event JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7. Entitlements & Session Bindings
CREATE TABLE entitlements (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id UUID REFERENCES routers(id),
    site_id UUID REFERENCES sites(id),
    service_type TEXT NOT NULL DEFAULT 'hotspot', -- 'hotspot' | 'pppoe'
    source TEXT NOT NULL, -- 'payment', 'voucher', 'grace', 'admin', 'recharge'
    source_id UUID,
    package_snapshot JSONB NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    bytes_limit BIGINT,
    bytes_used BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active', -- 'active', 'expired', 'revoked', 'grace'
    restore_token_hash BYTEA,
    phone TEXT,
    pppoe_username TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE session_bindings (
    entitlement_id UUID PRIMARY KEY REFERENCES entitlements(id) ON DELETE CASCADE,
    mac_address MACADDR,
    framed_ip INET,
    nas_id UUID,
    radius_username TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8. Vouchers (Direct Entitlement OR Account Top-up Refill)
CREATE TABLE vouchers (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    code_hash BYTEA NOT NULL,
    code_hint TEXT,
    package_snapshot JSONB NOT NULL,
    price_kobo BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'unused', -- 'unused', 'redeemed', 'void', 'expired'
    reseller_id UUID,
    batch_id UUID,
    expires_at TIMESTAMPTZ,
    redeemed_entitlement_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, code_hash)
);

-- 9. Agent Wallet Ledger
CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    phone TEXT NOT NULL,
    wallet_balance_kobo BIGINT NOT NULL DEFAULT 0 CHECK (wallet_balance_kobo >= 0),
    commission_rate NUMERIC(5, 2) DEFAULT 10.00,
    status TEXT NOT NULL DEFAULT 'active',
    UNIQUE (org_id, phone)
);

CREATE TABLE wallet_ledger (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL REFERENCES agents(id),
    entry_type TEXT NOT NULL, -- 'topup', 'voucher_issue', 'adjustment', 'reversal'
    amount_kobo BIGINT NOT NULL,
    balance_after_kobo BIGINT NOT NULL,
    idempotency_key TEXT NOT NULL,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, idempotency_key)
);

-- 10. Operating Expenses Ledger (P&L Tracking)
CREATE TABLE expense_ledger (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category TEXT NOT NULL, -- 'bandwidth_transit', 'tower_rent', 'electricity_fuel', 'hardware', 'staff_salary', 'other'
    title TEXT NOT NULL,
    amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
    expense_date DATE NOT NULL,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 11. Notification Audit Log
CREATE TABLE notification_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    channel TEXT NOT NULL, -- 'sms_termii', 'whatsapp', 'telegram'
    recipient TEXT NOT NULL,
    event_type TEXT NOT NULL, -- 'payment_receipt', 'expiry_warning', 'voucher_delivery', 'admin_alert'
    status TEXT NOT NULL, -- 'sent', 'failed', 'delivered'
    provider_ref TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 12. Transactional Outbox
CREATE TABLE outbox (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    aggregate_type TEXT NOT NULL,
    aggregate_id UUID NOT NULL,
    event_type TEXT NOT NULL, -- 'provision', 'upgrade', 'revoke', 'send_sms', 'send_whatsapp'
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending', -- 'pending', 'processing', 'done', 'dead'
    attempts INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- B-Tree Performance Indexes
CREATE INDEX idx_vouchers_code_hash ON vouchers(code_hash);
CREATE INDEX idx_payments_reference ON payments(paystack_reference);
CREATE INDEX idx_entitlements_phone ON entitlements(phone);
CREATE INDEX idx_entitlements_expires ON entitlements(expires_at);
CREATE INDEX idx_outbox_status ON outbox(status, next_attempt_at);
```

---

## 10. Multi-Channel Notifications (WhatsApp, Telegram, Termii SMS)

| Channel | Trigger Events | Technical Integration |
| :--- | :--- | :--- |
| **Termii SMS (`dnd`)** | • Transactional payment receipts<br>• 1-Click session restore link | Termii DND High-Priority SMS Route |
| **WhatsApp Business API** | • Receipt delivery with clickable restore URL<br>• Expiration warnings (24h & 3h prior)<br>• Voucher code dispatches | WhatsApp Business Cloud API Gateway |
| **Telegram Bot** | • Real-time sales notifications to WISP owner<br>• Router tunnel disconnect alerts<br>• Interactive bot commands (`/sales`, `/users`, `/routers`) | Telegram Bot API (`https://api.telegram.org/bot<token>/`) |

---

## 11. Phased Delivery Roadmap

```
+-----------------------------------------------------------------------------------+
| PHASE 0 — FOUNDATIONS (Week 1)                                                     |
| • Organization/Site/Router Schema, KMS Secret Encryption, WireGuard Hub          |
+-----------------------------------------------------------------------------------+
                                          │
                                          ▼
+-----------------------------------------------------------------------------------+
| PHASE 1 — ONLINE PAY & RADIUS FULFILLMENT (Weeks 2-3)                             |
| • PaymentIntent, Paystack BYOK Webhooks, Entitlements + FreeRADIUS Writer          |
+-----------------------------------------------------------------------------------+
                                          │
                                          ▼
+-----------------------------------------------------------------------------------+
| PHASE 2 — BANK TRANSFER GRACE & NOTIFICATIONS (Weeks 4-5)                        |
| • Three-Clock Grace Saga, Termii DND SMS, WhatsApp API & Telegram Bot Alerts      |
+-----------------------------------------------------------------------------------+
                                          │
                                          ▼
+-----------------------------------------------------------------------------------+
| PHASE 3 — AGENTS & EXPENSE LEDGER (Weeks 6-7)                                     |
| • Double-Entry Wallet Ledger, Batch Vouchers, Thermal BLE / PDF, Expense P&L      |
+-----------------------------------------------------------------------------------+
                                          │
                                          ▼
+-----------------------------------------------------------------------------------+
| PHASE 4 — PPPOE BROADBAND & MICRO SOCKET MODE (Week 8)                            |
| • PPPoE Service Plane, Static/Dynamic IP Pools, Socket Mode Fallback              |
+-----------------------------------------------------------------------------------+
```

---

## 12. Summary

Syntropy v4.1.0-COMPLETE provides an enterprise-ready engineering specification combining **Go (Golang 1.22+)**, **PostgreSQL 16 (PgBouncer)**, **FreeRADIUS**, and **WireGuard CGNAT Traversal** with Paystack BYOK online payments, multi-channel notifications (Termii, WhatsApp, Telegram), dual Hotspot/PPPoE service planes, and double-entry financial/operating expense accounting.
