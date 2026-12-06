# Syntropy — Documentation Index (SDLC)

| Field | Value |
| :--- | :--- |
| **Product** | **Syntropy** |
| **Company** | Salanium Technologies |
| **Tagline** | Order in the network. |
| **Date** | 2026-08-04 (rebrand); baseline 2026-08-03 |
| **Status** | Implementation-ready documentation baseline |
| **Brand authority** | [ADR-0001](./adr/0001-brand-syntropy.md) · [Brand identity](./brand/syntropy-brand-identity.md) |
| **Retired names** | NairaFi, JostiFi (not for customer-facing use) |

---

## Purpose

This folder is the **single source of truth** for product, architecture, interfaces, data, security, test, ops, and delivery. Engineers should not need oral history to start Phase 0.

**Brand one-liner**

> Syntropy brings syntropy to fragmented networks—unifying edge hardware, RADIUS authentication, and payment gateways into a single, high-performance control plane.

**Architectural mandate**

> **Syntropy Core** (Golang Web API) is the system of record and only service façade.  
> **Next.js** is where an organization signs in and works, and where guests use the captive portal. It never talks to PostgreSQL, FreeRADIUS, Paystack secrets, or routers.  
> The platform console is the same Next.js app on `admin.syntropy.com.ng` (`/platform/*`). Organizations sign in on the tenant host. **Pulse** stays Flutter. The 2026-10-28 Vite design is retired; see the [system console PRD](./prd/2026-11-01-system-console-prd.md).

---

## SDLC map

```
Research ──► PRD ──► HLD / Interface Spec ──► LLD + Data Model + OpenAPI
                                              │
                                              ├── Security design
                                              ├── Test strategy
                                              ├── Deployment + runbooks
                                              └── ADRs + standards
                                                      │
                                                      ▼
                                            Implementation plan (PR-01…30)
                                                      │
                                                      ▼
                                               Phase 0 coding
```

| Phase | Documents that gate it | Implementation |
| :--- | :--- | :--- |
| **Requirements** | PRD | — |
| **Architecture** | HLD, ADRs | — |
| **Detailed design** | LLD, data model, OpenAPI, security | — |
| **Ready to build** | Implementation plan + readiness checklist | Phase 0 |
| **Build** | Standards, test strategy | PR-01…30 |
| **Operate** | Deployment, runbooks | Staging → prod |

---

## Document catalog

### 0. Entry points

| Doc | Path | Role |
| :--- | :--- | :--- |
| **This index** | [`docs/README.md`](./README.md) | Navigation + SDLC map |
| **Brand identity** | [`brand/syntropy-brand-identity.md`](./brand/syntropy-brand-identity.md) | Name, suite, visual system |
| **Readiness checklist** | [`implementation/2026-08-03-readiness-checklist.md`](./implementation/2026-08-03-readiness-checklist.md) | Go / no-go before coding |
| **Implementation plan** | [`implementation/2026-08-03-syntropy-implementation-plan.md`](./implementation/2026-08-03-syntropy-implementation-plan.md) | PR-01…30, DoR/DoD |

### 1. Research & brand

| Doc | Path |
| :--- | :--- |
| **Brand identity (canonical)** | [`brand/syntropy-brand-identity.md`](./brand/syntropy-brand-identity.md) |
| Domain research | [`research/2026-08-03-syntropy-domain-research.md`](./research/2026-08-03-syntropy-domain-research.md) |
| Accounting implementation and rollout | [`implementation/2026-10-09-accounting-and-reporting.md`](./implementation/2026-10-09-accounting-and-reporting.md) |
| Financial accounting and money integrity | [`research/2026-10-09-financial-accounting-controls.md`](./research/2026-10-09-financial-accounting-controls.md) |
| Customer accounts implementation plan | [`implementation/2026-10-09-self-service-customer-accounts-plan.md`](./implementation/2026-10-09-self-service-customer-accounts-plan.md) |
| Deferred account wallets and renewals (R2/R3) | [`implementation/2026-10-09-customer-accounts-deferred-wallet-renewals.md`](./implementation/2026-10-09-customer-accounts-deferred-wallet-renewals.md) |
| Customer accounts research and scope | [`research/2026-10-08-self-service-customer-accounts-data-plans.md`](./research/2026-10-08-self-service-customer-accounts-data-plans.md) |
| Customer accounts design audit | [`research/2026-10-09-self-service-customer-accounts-audit.md`](./research/2026-10-09-self-service-customer-accounts-audit.md) |
| Multi-tenant external portal, FreeRADIUS, and WireGuard | [`research/2026-10-24-multitenant-external-portal-aaa.md`](./research/2026-10-24-multitenant-external-portal-aaa.md) |
| WISP organization / operator-company model | [`research/2026-12-06-wisp-organization-model.md`](./research/2026-12-06-wisp-organization-model.md) |
| SaaS org provisioning and plan assignment | [`research/2026-12-06-saas-org-provisioning-plans.md`](./research/2026-12-06-saas-org-provisioning-plans.md) |
| Platform CreateOrg + plans algorithm gap report | [`research/2026-12-06-org-create-algorithm-gap.md`](./research/2026-12-06-org-create-algorithm-gap.md) |
| Historical naming research (pre-Syntropy) | [`research/2026-08-03-brand-naming-jos-premium.md`](./research/2026-08-03-brand-naming-jos-premium.md) |

### 2. Requirements

| Doc | Path | Authority |
| :--- | :--- | :--- |
| **PRD** | [`prd/2026-08-03-syntropy-prd.md`](./prd/2026-08-03-syntropy-prd.md) | Product scope, FR/NFR, journeys, phases |
| **Pulse mobile PRD** | [`prd/2026-09-30-admin-mobile-prd.md`](./prd/2026-09-30-admin-mobile-prd.md) | Admin phone app: operate the network away from a desk |
| **Platform portal PRD** | [`prd/2026-11-01-system-console-prd.md`](./prd/2026-11-01-system-console-prd.md) | Where the owners of Syntropy operate companies, subscriptions, and activation codes. Not an organization app. |

### 3. Architecture & design

| Doc | Path | Authority |
| :--- | :--- | :--- |
| **HLD / Interface Spec** | [`design/2026-08-03-syntropy-hld-interface-spec.md`](./design/2026-08-03-syntropy-hld-interface-spec.md) | Component boundaries, **IF-*** contracts |
| Engineering redesign (deep) | [`2026-08-01-syntropy-system-redesign.md`](./2026-08-01-syntropy-system-redesign.md) | RADIUS maps, saga clocks, original DDL |
| **Data model** | [`design/2026-08-03-syntropy-data-model.md`](./design/2026-08-03-syntropy-data-model.md) | Migration-ready schema |
| **LLD critical modules** | [`design/lld/2026-08-03-syntropy-lld-critical-modules.md`](./design/lld/2026-08-03-syntropy-lld-critical-modules.md) | Algorithms, packages |
| **Security design** | [`design/2026-08-03-syntropy-security-design.md`](./design/2026-08-03-syntropy-security-design.md) | Threat model, auth matrix |
| **Router setup system** | [`design/2026-08-07-router-setup-system.md`](./design/2026-08-07-router-setup-system.md) | Guided MikroTik onboarding: wait-for-online, Phase A/B config, ports/DNS/DHCP/Hotspot/PPPoE |
| **VPS edge plane + org inventory** | [`design/2026-08-07-vps-edge-plane-org-provisioning.md`](./design/2026-08-07-vps-edge-plane-org-provisioning.md) | Single VPS; host WG; Docker core+edge via deploy script; org create = DB inventory only |
| **Contabo / VPS install** | [`ops/2026-08-07-contabo-vps-install.md`](./ops/2026-08-07-contabo-vps-install.md) | `deploy/vps/deploy.sh` one-command deploy |
| **OpenShip VPS** | [`ops/2026-10-03-openship-vps-self-deploy.md`](./ops/2026-10-03-openship-vps-self-deploy.md) | New project on the existing OpenShip server; edge serves `syntropy.com.ng` |
| **Multi-tenant external portal and AAA** | [`design/2026-10-24-multitenant-external-portal-aaa.md`](./design/2026-10-24-multitenant-external-portal-aaa.md) | Earlier draft. Input to the 2026-10-28 design. Not re-reviewed on its own. |
| **Multi-tenant SaaS** | [`design/2026-10-28-multitenant-saas-and-vite-admin.md`](./design/2026-10-28-multitenant-saas-and-vite-admin.md) | Org isolation and RADIUS tiers. The Vite console described there is retired: the platform console is Next.js on the admin host. |

### 4. Domain language

| Doc | Path |
| :--- | :--- |
| Domain model | [`domain/2026-08-03-syntropy-domain-model.md`](./domain/2026-08-03-syntropy-domain-model.md) |

### 5. API contracts

| Doc | Path |
| :--- | :--- |
| OpenAPI guide | [`api/README.md`](./api/README.md) |
| **OpenAPI 3.1** | [`api/openapi-v1.yaml`](./api/openapi-v1.yaml) |

### 6. Architecture Decision Records

| Doc | Path |
| :--- | :--- |
| ADR index | [`adr/README.md`](./adr/README.md) |
| ADR-0001 Brand | [`adr/0001-brand-syntropy.md`](./adr/0001-brand-syntropy.md) |
| ADR-0002 Go + Next.js | [`adr/0002-go-api-nextjs-split.md`](./adr/0002-go-api-nextjs-split.md) |
| ADR-0003 Paystack BYOK | [`adr/0003-paystack-byok.md`](./adr/0003-paystack-byok.md) |
| ADR-0004 Hybrid AAA | [`adr/0004-radius-first-hybrid-aaa.md`](./adr/0004-radius-first-hybrid-aaa.md) |
| ADR-0005 Money + outbox | [`adr/0005-money-kobo-outbox.md`](./adr/0005-money-kobo-outbox.md) |
| ADR-0006 Entitlement ID | [`adr/0006-entitlement-identity.md`](./adr/0006-entitlement-identity.md) |
| ADR-0007 WireGuard fleet | [`adr/0007-wireguard-cgnat-fleet.md`](./adr/0007-wireguard-cgnat-fleet.md) |
| ADR-0008 VPS edge plane (UDP) | [`adr/0008-vps-edge-plane-udp.md`](./adr/0008-vps-edge-plane-udp.md) |
| ADR-0009 Postgres HA | [`adr/0009-postgres-ha-not-multimaster.md`](./adr/0009-postgres-ha-not-multimaster.md) |
| ADR-0010 Emergency access | [`adr/0010-local-bypass-emergency-profile.md`](./adr/0010-local-bypass-emergency-profile.md) |
| ADR-0011 Pulse = Flutter client | [`adr/0011-pulse-flutter-client.md`](./adr/0011-pulse-flutter-client.md) |
| ADR-0012 Voucher code is not an AAA secret | [`adr/0012-voucher-code-not-aaa-secret.md`](./adr/0012-voucher-code-not-aaa-secret.md) |
| ADR-0013 Tenant provisioning posture | [`adr/0013-tenant-provisioning-posture.md`](./adr/0013-tenant-provisioning-posture.md) |

### 7. Quality & operations

| Doc | Path |
| :--- | :--- |
| Test strategy | [`test/2026-08-03-syntropy-test-strategy.md`](./test/2026-08-03-syntropy-test-strategy.md) |
| Deployment / environments | [`ops/2026-08-03-syntropy-deployment.md`](./ops/2026-08-03-syntropy-deployment.md) |
| OpenShip self-deploy | [`ops/2026-10-03-openship-vps-self-deploy.md`](./ops/2026-10-03-openship-vps-self-deploy.md) |
| Ops runbooks | [`ops/2026-08-03-syntropy-runbook-skeleton.md`](./ops/2026-08-03-syntropy-runbook-skeleton.md) |

### 8. Engineering standards

| Doc | Path |
| :--- | :--- |
| Coding standards | [`standards/2026-08-03-coding-standards.md`](./standards/2026-08-03-coding-standards.md) |
| Monorepo conventions | [`standards/2026-08-03-monorepo-conventions.md`](./standards/2026-08-03-monorepo-conventions.md) |

---

## Interface ID cheat sheet

| ID | Edge |
| :--- | :--- |
| IF-WEB-API | Next.js ↔ Go API |
| IF-API-PG | Go ↔ PostgreSQL app schema |
| IF-API-RADIUS-SQL | Workers ↔ FreeRADIUS SQL |
| IF-NAS-RADIUS | MikroTik ↔ FreeRADIUS (UDP 1812/1813 public) |
| IF-WRK-COA | Worker → hub-agent → NAS CoA (over WG) |
| IF-API-ROSAPI | Socket mode over WG |
| IF-WG-NAS / IF-API-WG | Tunnel + hub control |
| IF-PAYSTACK-API / WH | Paystack out + webhooks |
| IF-API-TERMII / WA / TG | Comms |
| IF-BROWSER-HS / PORTAL | Captive + Hotspot login |

Full contracts: **HLD**.

---

## The Syntropy Suite

| Product | Role |
| :--- | :--- |
| **Core** | Go API, PostgreSQL, KMS control plane |
| **Edge** | MikroTik agents, tunnels, telemetry uplink |
| **Gate** | Captive portal (packages + payments) |
| **Radius** | Managed FreeRADIUS AAA |
| **Ledger** | Billing truth (webhooks ↔ accounting) |
| **Pulse** | Real-time telemetry dashboard |

Full definitions: [brand identity](./brand/syntropy-brand-identity.md).

## Hostnames (SaaS)

| Host | Serves |
| :--- | :--- |
| `api.syntropy.io` | **Core** — Go API + webhooks |
| `gate.syntropy.io` | **Gate** — captive portal (Next.js) |
| `app.syntropy.io` | Admin + agent + **Pulse** (Next.js) |
| `radius.syntropy.io` | **Radius** — FreeRADIUS Auth/Acct (UDP) |
| `hub.syntropy.io` | WireGuard hub (ops) |

---

## Suggested reading order (new engineer)

1. This index  
2. PRD §§1–6 (vision, architecture)  
3. HLD §§1, 4, 8–10 (components, interfaces, sequences)  
4. Domain model + data model  
5. LLD for your module  
6. OpenAPI paths you own  
7. Coding standards + monorepo conventions  
8. Implementation plan PR for your phase  
9. Test strategy + security checklist for that PR  

---

## Document ownership

| Area | Owner role |
| :--- | :--- |
| PRD | Product Owner |
| HLD / ADRs | Tech Lead |
| Data model / OpenAPI / LLD | Backend Lead |
| Security | Tech Lead + Security review |
| Test strategy | QA / Tech Lead |
| Ops | Backend + Network lead |
| Standards | Engineering team |

**Change control:** Breaking interface or money-path changes require HLD revision + ADR (if architectural) + OpenAPI bump. Cosmetic doc edits need no ADR.

---

## Implementation start gate

Do **not** start Phase 0 until [`implementation/2026-08-03-readiness-checklist.md`](./implementation/2026-08-03-readiness-checklist.md) is signed.

First code PR: **PR-01** monorepo skeleton (see implementation plan).

---

*Syntropy by Salanium Technologies — Order in the network. Documentation baseline 2026-08-03; rebrand 2026-08-04.*

- [Customer accounts R1 release and rollout](implementation/2026-10-09-customer-accounts-release.md)
- [ADR 0015: Customer account ownership](adr/0015-customer-account-ownership.md)
