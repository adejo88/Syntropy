# Comprehensive Feature Requirements Catalog: Hotspot Business Owner App

**Product:** Syntropy Owner Dashboard (`app.syntropy.io`)  
**Target User:** Hotspot Business Owners, WISP Operators, Franchise Managers, Network Engineers  
**Scope:** Complete functional specification of all owner-side capabilities required to operate, monetize, and scale a multi-site WiFi & Fixed-Wireless Broadband network.

---

## Executive Summary & Market Research Background

Operating a modern WiFi Hotspot or WISP (Wireless Internet Service Provider) business requires a single, unified control plane that bridges **network engineering (RADIUS/MikroTik)**, **e-commerce billing (Paystack/Mobile Money)**, **reseller distribution (agents/vouchers)**, and **financial control (P&L ledgers)**.

Syntropy addresses the core pain points of traditional setups:
- **Revenue Leakage:** Eliminated via double-entry atomic ledgers, immutable price snapshots, and instant automated RADIUS enforcement.
- **CGNAT Reachability:** Overcome via reverse WireGuard tunnels from routers to the central cloud API.
- **Payment Reconciliation:** Solved with BYOK (Bring Your Own Key) Paystack webhooks and a 3-clock grace model for bank transfers.
- **Offline / Cash Sales:** Handled through an agent prepaid wallet model with thermal BLE receipt printing and A4 voucher grid exports.

Below is the exhaustive, structured catalog of features required in the **Owner App**.

---

## 1. Organization, Multi-Site & Fleet Management

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **FLT-01** | Multi-Tenant Organization Workspace | Switch between multiple business entities or franchises under one owner login. Each organization maintains isolated billing, users, packages, and hardware. | P0 |
| **FLT-02** | Multi-Site / Location Hierarchy | Group routers and hotspots by physical location (e.g., *Campus A*, *Lekki Estate*, *Central Station Cafe*). View revenue, active users, and traffic per site. | P0 |
| **FLT-03** | Router Onboarding & Script Generator | Add routers (MikroTik RouterOS, Ubiquiti, etc.) and generate automated bootstrap scripts (`.rsc`) containing walled garden domains, RADIUS secrets, and reverse WireGuard tunnel setups. | P0 |
| **FLT-04** | Dual Enforcement Mode Selector | Configure router enforcement mode per device: **R1 RADIUS** (FreeRADIUS SQL + CoA for high throughput) or **S1 Socket** (Direct RouterOS API via WireGuard for micro sites <50 users). | P0 |
| **FLT-05** | WireGuard Reverse Tunnel Telemetry | Monitor real-time reverse tunnel status for routers behind CGNAT (Starlink, MTN/Airtel 5G, Fiber NAT). Track `last_handshake_at`, latency, and packet loss. | P0 |
| **FLT-06** | Hardware Resource Telemetry | Display live CPU load, memory utilization, uptime, temperature, and active interface throughput for managed edge routers. | P1 |
| **FLT-07** | Automated Outage & Down Alerts | Instant notification (Telegram bot, WhatsApp, SMS, Email) when a router loses WireGuard handshake or RADIUS heartbeat beyond a configurable threshold (e.g., 2 mins). | P0 |
| **FLT-08** | Site-Specific Branding & Splash Mapping | Assign custom captive portal themes, logos, terms of service, and support contacts per location. | P1 |

---

## 2. Package, Tariff & Bandwidth Shaping Policy Engine

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **PKG-01** | Dual Service Plan Support | Define packages for both **Hotspot (Transient WiFi)** and **PPPoE (Residential/Business Fixed Wireless)** within the same interface. | P0 |
| **PKG-02** | Multi-Metric Tariff Builder | Configure pricing (`price_kobo` in integer minor units), validity duration, data caps (MB/GB), download/upload speed limits (kbps/Mbps), and burst rates. | P0 |
| **PKG-03** | Simultaneous Device / Shared-Users | Set maximum concurrent logins permitted per package/voucher (e.g., 1 user for solo hotspot, 5 users for family/estate plan). | P0 |
| **PKG-04** | Expiry Clock Policies | Select expiry counting method: **Uptime Clock** (counts down only when user is actively logged in) vs **Wall-Clock / Calendar Expiry** (counts down continuously from first login). | P0 |
| **PKG-05** | Fair Usage Policy (FUP) Throttling | Auto-throttle download/upload speeds to a fallback rate (e.g., 512 kbps) once a subscriber consumes their primary data quota instead of disconnecting them. | P1 |
| **PKG-06** | Time-of-Day / Off-Peak Rules | Schedule time-restricted packages (e.g., Night Unlimited Plans valid 11 PM–6 AM, Weekend Specials). | P1 |
| **PKG-07** | Promo Codes & Flash Discounts | Create promotional discount codes with usage limits, percentage/flat discounts, and expiration windows. | P1 |
| **PKG-08** | Immutable Package Price Snapshotting | Guarantee that active payment intents capture an immutable price/duration snapshot so editing a package never alters pending or paid transactions. | P0 |

---

## 3. Multi-Channel Payment Gateways & Settlement (BYOK)

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **PAY-01** | Paystack BYOK (Bring Your Own Key) | Owner inputs Paystack Public & Secret Keys. All end-user payments flow directly into the owner's bank account; platform never holds funds. | P0 |
| **PAY-02** | Dedicated Virtual Accounts (NUBAN) | Automatic generation of dedicated bank transfer account numbers for instant bank-transfer checkout on Paystack. | P0 |
| **PAY-03** | Three-Clock Grace Bank-Transfer Engine | Configurable 3-clock policy for slow bank transfer settlements via NIBSS: **Grace Window** (5 min rate-limited access), **Intent Expiry** (1h open window), and **Late Fulfill Window** (7-day manual/auto recovery). | P0 |
| **PAY-04** | Multi-Gateway Support (Extensible) | Framework to enable alternative local gateways (Flutterwave, Monnify, M-Pesa, Stripe) per tenant organization. | P1 |
| **PAY-05** | Real-Time Webhook Verification | Isolated per-tenant webhook path token with HMAC-SHA512 signature verification to prevent fraudulent callback injection. | P0 |
| **PAY-06** | Manual Payment Reconciliation Tool | Admin tool to force-verify stuck Paystack references via API lookup and manually grant/extend access if webhooks fail. | P1 |
| **PAY-07** | Automated Refund & Dispute Revocation | Automatically trigger RADIUS CoA disconnect and revoke entitlement when a payment transaction is disputed or refunded. | P1 |

---

## 4. Reseller, Agent & POS Voucher Distribution System

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **AGT-01** | Agent & POS Kiosk Management | Onboard cash agents, POS operators, and retail partners with independent phone/PIN credentials and role permissions. | P0 |
| **AGT-02** | Prepaid Agent Wallet System | Double-entry ledger tracking agent prepaid balances. Prevents overdrafts with DB-enforced atomic `balance >= 0` check constraints. | P0 |
| **AGT-03** | Owner Wallet Top-Up & Credit Control | Owner can credit or debit agent wallets with automated double-entry ledger entries and audit timestamps. | P0 |
| **AGT-04** | Bulk Voucher Code Generator | Generate large batches of voucher codes with customizable length, prefix, character set, and expiration dates. Codes stored securely using SHA-256 hashing. | P0 |
| **AGT-05** | Web Bluetooth ESC/POS Thermal Printing | Send 58mm / 80mm thermal receipt payloads directly from the Next.js Agent PWA to Bluetooth/USB receipt printers (includes QR code for instant scanning). | P0 |
| **AGT-06** | A4 PDF Voucher Grid Exporter | Export generated voucher batches as printable A4 / Letter PDF grids formatted for physical cutting and retail display. | P0 |
| **AGT-07** | Commission & Profit-Sharing Rules | Define commission rates per agent (e.g., 10% instant discount on voucher purchase or post-paid commission payout). | P1 |
| **AGT-08** | Voucher Redemption Policies | Configure vouchers to either issue a new access entitlement or top-up an existing user account's data/time balance. | P0 |

---

## 5. Subscriber Management & Real-Time AAA (Auth, Rate, Accounting)

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **AAA-01** | Live Session Monitor & Dashboard | Real-time table of all active hotspot and PPPoE sessions displaying username, IP address, MAC address, site, connected router, uptime, and live upload/download traffic. | P0 |
| **AAA-02** | Real-Time RADIUS CoA / Disconnect | Trigger instant RADIUS Change of Authorization (CoA) or Disconnect Messages (DM) to kick sessions, upgrade grace users to paid tiers, or apply speed changes without requiring reconnect. | P0 |
| **AAA-03** | MAC-Based Device Binding & Recovery | Bind entitlements to client MAC addresses while supporting MAC randomization recovery via phone OTP or session restoration tokens. | P0 |
| **AAA-04** | PPPoE Broadband Subscriber Management | Full lifecycle management for fixed wireless subscribers: credential generation, Framed-IP / IP pool assignment, monthly auto-renewals, and soft-disconnect redirects on overdue bills. | P0 |
| **AAA-05** | Free Trial / Freemium Access Control | Enable free trial access (e.g., 15 minutes free per day per MAC) with strict rate limits and daily MAC cooldown timers to capture leads. | P1 |
| **AAA-06** | Manual Entitlement Grant & Overrides | Owner capability to manually grant, extend, pause, or terminate user access entitlements for VIPs, testing, or customer service resolution. | P0 |
| **AAA-07** | Real-Time Interim Accounting Sync | Process FreeRADIUS interim accounting packets (default 120s) to maintain accurate byte counters and auto-revoke access upon data cap exhaustion. | P0 |

---

## 6. Financial Management, Ledger & P&L Reporting

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **FIN-01** | Unified Double-Entry Payment Ledger | Immutable financial ledger recording all incoming gross revenue by payment channel (Card, USSD, Bank Transfer, Agent Wallet, Cash Voucher). | P0 |
| **FIN-02** | Operational Expense (OPEX) Ledger | Log network operational expenses categorized by category: *Bandwidth Transit*, *Tower Rent*, *Diesel / Electricity*, *Hardware Repair*, *Staff Salary*, *Marketing*. | P1 |
| **FIN-03** | Automated P&L (Profit & Loss) Statement | Calculate net profitability in real time: `Net Profit = Gross Revenue - Operational Expenses - Agent Commissions`. | P1 |
| **FIN-04** | Revenue Breakdown Analytics | Visual charts displaying revenue trends sliced by Site/Location, Package Type, Payment Method, and Time Period (Daily, Weekly, Monthly). | P0 |
| **FIN-05** | Exportable Financial Audit Reports | Export full transaction logs, tax reports, and ledger summaries in CSV, Excel, and PDF formats. | P1 |
| **FIN-06** | Fraud & Anomaly Detection | Automated alerts for suspicious activity such as voucher brute-force attempts, duplicate webhook references, or abnormal agent wallet debits. | P1 |

---

## 7. Network Telemetry, Real-Time Monitoring & Alerts (Pulse)

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **PLS-01** | Real-Time Bandwidth Pulse (Mbps Charts) | Live streaming bandwidth charts displaying aggregate download/upload throughput across all sites or filtered by individual router. | P0 |
| **PLS-02** | Active Concurrent Sessions Counter | Real-time gauge of active online users vs historical peak concurrency. | P0 |
| **PLS-03** | Site Health Status Grid | Overview card grid showing online/offline status, latency, packet loss, and connected user count for every deployment site. | P0 |
| **PLS-04** | Telegram Operations Bot | Interactive Telegram bot for network owners: receive instant sales pings, router outage alerts, and run quick slash commands (`/sales`, `/users`, `/routers`). | P1 |
| **PLS-05** | WhatsApp & SMS Alerts for Admins | Critical system notifications delivered via WhatsApp or Termii DND SMS when total throughput drops or high-risk events occur. | P1 |

---

## 8. Captive Portal Customizer & Marketing Engine

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **PRT-01** | Portal Theme & Branding Editor | Customize colors, typography, background images, logo, and welcome messages to match the venue's brand identity. | P0 |
| **PRT-02** | Walled Garden Domain Manager | Manage whitelist of external domains (Paystack, bank apps, CDN assets, Apple/Android captive check hosts) accessible before login. | P0 |
| **PRT-03** | Guest WiFi Lead Capture | Collect customer details (Phone Number, Email, Name) on the splash page prior to package selection for marketing CRM. | P1 |
| **PRT-04** | Video / Ad Interstitial Splash | Display mandatory 15-second sponsor video or banner ad before granting free/trial internet access. | P2 |
| **PRT-05** | Multi-Language Portal Support | Toggle portal splash language between English, Hausa, Yoruba, Igbo, French, etc., based on user browser preference. | P1 |

---

## 9. Customer Support, Restoration & Notification Center

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **NOT-01** | Multi-Channel Comms Engine | Integrated messaging router sending transactional notifications via **Termii DND SMS**, **WhatsApp Business**, and **Telegram**. | P0 |
| **NOT-02** | Payment Receipts & Access Credentials | Instant delivery of purchase receipts, Wi-Fi passwords, or PPPoE credentials via SMS/WhatsApp upon successful payment. | P0 |
| **NOT-03** | Expiry Warning Reminders | Automated pre-expiry warnings sent to subscribers 24 hours, 3 hours, and 30 minutes before data/time plan expiration. | P1 |
| **NOT-04** | Account Self-Restoration Flow | Allow users who changed devices or cleared cookies to restore active access via phone OTP or secret recovery link. | P0 |
| **NOT-05** | Customer Support Ticket / Contact Widget | Embed support phone numbers, WhatsApp direct chat link, or helpdesk widget directly on captive portal and user status pages. | P1 |

---

## 10. Security, RBAC, Audit Trails & SaaS Operations

| Feature ID | Feature Name | Description & Specification | Priority |
| :--- | :--- | :--- | :--- |
| **SEC-01** | Role-Based Access Control (RBAC) | Granular permission roles: `owner` (full access & financial control), `admin` (fleet & packages), `cashier` (agent top-ups only), `viewer` (read-only monitoring). | P0 |
| **SEC-02** | Immutable Admin Audit Log | Record all administrative actions (price changes, credential updates, manual entitlement grants, wallet top-ups) with actor ID, IP address, and timestamp. | P0 |
| **SEC-03** | KMS Envelope Key Encryption | Encrypt sensitive tenant credentials (Paystack Secret Keys, Termii API Keys, Router API Passwords, RADIUS secrets) using envelope KMS encryption at rest. | P0 |
| **SEC-04** | API Key & Webhook Token Management | Generate, rotate, and manage API keys for external integrations (ERP, billing, CRM) with IP whitelisting. | P1 |
| **SEC-05** | Data Privacy & NDPR/GDPR Compliance | Tools for compliance with Nigerian Data Protection Regulation (NDPR): PII retention policies, MAC anonymization options, and data export/deletion tools. | P1 |
| **SEC-06** | Platform Health & Status Overview | System diagnostic page monitoring API health (`/healthz`), Database pool connection, RADIUS engine status, and Outbox queue backlog. | P0 |

---

## Summary of Feature Priority Distribution

- **P0 (Launch Critical - MVP):** 36 features — Fundamental to operating a leak-free, multi-tenant hotspot & PPPoE business.
- **P1 (High Priority - Phase 2):** 21 features — Advanced analytics, automation, multi-channel comms, and OPEX tracking.
- **P2 (Roadmap - Enterprise):** 1 feature — Ad interstitials & video monetization.

---
*Catalog maintained for Syntropy by Salanium Technologies.*
