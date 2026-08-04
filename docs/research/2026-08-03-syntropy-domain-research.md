# Syntropy Domain Research Notes

**Date:** 2026-08-03  
**Purpose:** Primary-source research to ground the Syntropy Product Requirements Document (PRD v1.0).  
**Inputs:** Redesign draft `2026-08-01-syntropy-system-redesign.md` + market/docs research.  
**Status:** Research complete — informs PRD, not engineering authority.

---

## 1. Market Context: African / Nigerian WISP Billing

### 1.1 Competitive pattern (SmartPay Radius, FreeISPRadius, Splynx, ISPbox, Jasiyo)

Successful regional ISP/WISP platforms converge on a **single control plane** that covers:

| Capability | Why it matters |
| :--- | :--- |
| **PPPoE subscriber billing** | Residential/business fixed wireless & fiber; username/password AAA |
| **Hotspot + vouchers** | Transient WiFi (cafés, estates, transport, campuses) |
| **Static IP** | Business SLA customers (secondary for Phase 1) |
| **MikroTik-first integration** | Dominant NAS in African WISP fleets |
| **Local payments** | Mobile money / bank / card — market-specific (M-Pesa KE, Paystack NG) |
| **Cloud multi-router management** | Fleet ops; often via reverse VPN for CGNAT |
| **Automated renewals & disconnect** | Reduce manual cash-collector work |
| **Reports & agent channels** | Cash agents, resellers, thermal receipts |

**Implication for Syntropy:** Dual Hotspot + PPPoE, Paystack BYOK (Nigeria), agent wallets, and MikroTik+RADIUS are table stakes — not differentiators alone. Differentiation is **grace bank-transfer UX**, **zero fund custody (pure BYOK)**, **CGNAT-native WireGuard fleet**, and **multi-channel Nigerian comms (Termii DND + WhatsApp + Telegram)**.

### 1.2 Pricing models observed

- **Revenue share** on hotspot (e.g. ~1.9% of hotspot revenue — SmartPay).
- **Per active PPPoE subscriber / month** flat fee.
- Syntropy may later monetize via SaaS seat + router count; PRD should keep pricing flexible.

---

## 2. Payments (Paystack) — Primary Source Findings

Sources: [Paystack Webhooks](https://paystack.com/docs/payments/webhooks/), [Verify Payments](https://paystack.com/docs/payments/verify-payments/), [Payment Channels](https://paystack.com/docs/payments/payment-channels/), [Dedicated Virtual Accounts](https://paystack.com/docs/payments/dedicated-virtual-accounts/).

| Finding | Engineering implication |
| :--- | :--- |
| Webhooks carry `x-paystack-signature` = **HMAC-SHA512** of body with secret key | Per-tenant secret must be used for verification (BYOK) |
| Prefer **webhooks** for success confirmation; verify API is fallback | Saga: ACK webhook fast → outbox → fulfill; optionally re-verify via API |
| `charge.success` is the primary success event | Map to PaymentIntent `paid` → entitlement provision |
| Bank transfer / dedicated NUBAN: only reliable signal is **webhook after NIBSS settles** | Three-clock grace model remains justified |
| Paystack amounts are in **kobo** (integer minor units) | Aligns with int64 Kobo domain rule |
| Webhooks are at-least-once | Idempotent payment insert on `paystack_transaction_id` / reference |

**BYOK multi-tenancy note:** Each org owns its own Paystack keys and webhook path token so Syntropy never mixes merchant secrets. Unique path tokens avoid single global webhook ambiguity.

---

## 3. RADIUS / MikroTik AAA

Sources: FreeRADIUS CoA docs, MikroTik community patterns.

| Finding | Engineering implication |
| :--- | :--- |
| FreeRADIUS supports **Disconnect** and **CoA** (Change of Authorization) after auth | Grace upgrade, revoke, rate change without waiting for re-auth |
| CoA/DM: UDP; NAS must enable **incoming RADIUS** | Router provisioning scripts must enable `/radius incoming` |
| `Session-Timeout` is per-session; total wall-clock packages need remaining-time recompute on re-auth | Store `expires_at` on entitlement; emit remaining seconds |
| MikroTik vendors: `Mikrotik-Rate-Limit`, `Mikrotik-Recv-Limit`, `Mikrotik-Xmit-Limit` | Package model maps cleanly to hotspot attributes |
| Interim accounting (~120s) common for byte tracking | Use Acct-Interim-Interval; update `bytes_used` |
| Tunnel loss: local NAS timeout still enforces | Offline resilience: absolute Session-Timeout on NAS |

**RADIUS-first vs Socket-mode:** Industry default for multi-router WISPs is centralized FreeRADIUS SQL. Socket/API mode is a valid micro-site fallback (<50 concurrent).

---

## 4. CGNAT & WireGuard Fleet Reachability

Sources: WireGuard NAT/CGNAT operational guides; `PersistentKeepalive` man-page behavior.

| Finding | Engineering implication |
| :--- | :--- |
| Nigerian last-mile (MTN/Airtel 5G, Starlink, fiber CGNAT) often blocks inbound | Reverse tunnels: router initiates outbound WG to cloud hub |
| `PersistentKeepalive = 25` keeps NAT mapping alive | Match redesign KD; monitor `last_handshake_at` |
| Hub holds public endpoint; edge is client | Cloud WireGuard hub is a first-class infrastructure component |
| MTU issues over UDP tunnels common | Document MTU guidance (e.g. 1280–1420) in ops runbooks |

---

## 5. Nigerian Communications (Termii)

Source: [Termii Messaging API](https://developers.termii.com/messaging-api).

| Finding | Engineering implication |
| :--- | :--- |
| `channel: dnd` required for transactional SMS (OTP, receipts) past DND restrictions | Default receipts/restore links on DND route |
| `generic` is promotional; subject to MTN night-time blocks | Never use generic for payment receipts |
| Phone format: international `234…` | Normalize Nigerian MSISDNs at API boundary |
| WhatsApp also available via Termii channel | Can simplify multi-channel; still support Meta Cloud API / Telegram as specified |

Termii is already used by Paystack for transactional OTPs — high trust for Nigerian delivery.

---

## 6. Architecture Pattern: Go API + Next.js SPA/App Router

Industry BFF/API split for multi-tenant SaaS:

```
Browser / Captive Portal
        │
        ▼
 Next.js (App Router)  ── UI only: SSR/SSG, RSC, cookies, client state
        │ HTTPS (JSON REST + optional WS)
        ▼
 Go Web API (Chi)      ── ALL business services, authz, webhooks, workers
        │
        ├── PostgreSQL
        ├── FreeRADIUS SQL
        ├── Outbox workers
        ├── WireGuard / RouterOS
        └── Paystack / Termii / WhatsApp / Telegram
```

**Why Go for the API plane**

- Concurrent RADIUS/webhook/outbox workers with low memory footprint.
- Strong typing for money (int64 kobo) and multi-tenant isolation.
- Single binary deploy (SaaS + self-host).
- Chi remains stdlib-compatible and lightweight.

**Why Next.js for the frontend**

- Captive portal + admin PWA + agent console from one monorepo app (or route groups).
- Server Components for public marketing/portal shells; client components for pay widgets / Bluetooth print.
- **Must not own business rules** — only call Go API. Session: JWT/cookie issued by Go; Next.js can use Route Handlers only as thin BFF passthrough if CORS/cookie domain requires it (optional; prefer direct API subdomain).

**Recommended hostnames**

| Host | Role |
| :--- | :--- |
| `app.syntropy.io` | Next.js admin / agent / org dashboard |
| `gate.syntropy.io` | Captive portal (Next.js) |
| `api.syntropy.io` | Go public API + webhooks |
| Internal | FreeRADIUS, PgBouncer, WireGuard hub, workers |

---

## 7. SDLC / PRD Best Practices Applied

Modern PRDs that drive successful SDLC share:

1. **Problem & outcomes** before features.
2. **Measurable success metrics** (SLIs, business KPIs).
3. **Personas + critical user journeys** with acceptance criteria.
4. **Prioritized requirements** (P0/P1/P2 or MoSCoW).
5. **Explicit non-goals** and phased scope.
6. **Architecture constraints** as requirements, not afterthoughts.
7. **NFRs** (security, multi-tenancy, money correctness, availability).
8. **API contracts at capability level** (not full OpenAPI dump in PRD).
9. **Risks, compliance, open questions**.
10. **Traceability** from requirement → phase → acceptance test.

The redesign doc is an **engineering design authority** (schema, RADIUS maps, sagas). The PRD is the **product + delivery contract** that engineering implements against.

---

## 8. Gaps Found in Redesign (to close in PRD)

| Gap | PRD treatment |
| :--- | :--- |
| No first-class **Next.js** product surface | Architecture: Go API + Next.js only clients |
| Auth/RBAC for humans underspecified | Define org members, sessions, agent auth |
| Observability / SLOs missing | Define latency, webhook ACK, provision SLOs |
| GDPR/NDPR, audit logs light | Security & compliance section |
| Rate limits, abuse on captive portal | NFR + grace rate limits as requirements |
| Test strategy absent | SDLC quality gates |
| Self-host vs SaaS divergence | Deployment requirements |
| Static IP / tickets / TR-069 correctly out of scope | Keep in non-goals |

---

## 9. Source Index

- Paystack: webhooks, verify, channels, dedicated VA docs  
- FreeRADIUS: CoA / Disconnect documentation  
- Termii: Messaging API (DND vs generic)  
- WireGuard: PersistentKeepalive / CGNAT operational literature  
- Competitors: SmartPay Radius, Splynx-class ISP billing feature sets  
- Internal: `2026-08-01-syntropy-system-redesign.md` v4.1.0  

---

*End of research notes.*
