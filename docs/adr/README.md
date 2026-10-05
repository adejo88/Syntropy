# Syntropy Architecture Decision Records

| Field | Value |
| :--- | :--- |
| **Product** | Syntropy |
| **Company** | Salanium Technologies |
| **Format** | MADR-lite (Status, Context, Decision, Consequences) |
| **Location** | `docs/adr/` |

ADRs record **accepted** technical and product architecture choices. Interface detail lives in the HLD; schema depth in the redesign doc. New decisions that reverse a KD-HLD or these ADRs require a superseding ADR.

---

## Index

| ADR | Title | Status | Date |
| :--- | :--- | :--- | :--- |
| [0001](./0001-brand-syntropy.md) | Brand locked as Syntropy (Salanium Technologies + suite) | Accepted | 2026-08-04 |
| [0002](./0002-go-api-nextjs-split.md) | Go API + Next.js split | Accepted | 2026-08-03 |
| [0003](./0003-paystack-byok.md) | Paystack BYOK (tenant-owned keys) | Accepted | 2026-08-03 |
| [0004](./0004-radius-first-hybrid-aaa.md) | RADIUS-first hybrid AAA (public Auth/Acct, CoA over WG) | Accepted | 2026-08-03 |
| [0005](./0005-money-kobo-outbox.md) | Money as int64 kobo + transactional outbox | Accepted | 2026-08-03 |
| [0006](./0006-entitlement-identity.md) | Entitlement UUID as access identity | Accepted | 2026-08-03 |
| [0007](./0007-wireguard-cgnat-fleet.md) | WireGuard reverse tunnels for CGNAT fleet + CoA | Accepted | 2026-08-03 |
| [0008](./0008-vps-edge-plane-udp.md) | VPS edge plane for UDP (RADIUS, WG) | Accepted | 2026-08-03 |
| [0009](./0009-postgres-ha-not-multimaster.md) | Postgres HA is primary + standby, not multi-master | Accepted | 2026-08-22 |
| [0010](./0010-local-bypass-emergency-profile.md) | Constrained 10-minute emergency access (not type=bypassed) | Accepted | 2026-08-22 |
| [0011](./0011-pulse-flutter-client.md) | Pulse admin mobile is a Flutter client of the Go API | Accepted | 2026-09-30 |
| [0012](./0012-voucher-code-not-aaa-secret.md) | Voucher code redeems, it does not authenticate | Accepted | 2026-10-03 |
| [0013](./0013-tenant-provisioning-posture.md) | Tenant provisioning closed by default; CLI bootstrap path | Accepted | 2026-10-03 |
| [0014](./0014-hotspot-pap-open-wifi-posture.md) | Hotspot PAP over the open LAN: accepted risk with named compensating controls | Accepted | 2026-10-04 |

---

## Mapping to HLD key decisions

| ADR | Primary KD-HLD |
| :--- | :--- |
| 0001 | KD-HLD-13 (rename orthogonal); brand lock product decision |
| 0002 | KD-HLD-1, KD-HLD-2, KD-HLD-17 |
| 0003 | KD-HLD-9 |
| 0004 | KD-HLD-4, KD-HLD-6, KD-HLD-14, KD-HLD-16, KD-HLD-19 |
| 0005 | KD-HLD-5, KD-HLD-10, KD-HLD-18 |
| 0006 | KD-HLD-11, KD-HLD-15 |
| 0007 | KD-HLD-6, KD-HLD-7, KD-HLD-8 |
| 0012 | KD-HLD-11 (entitlement as access identity); corrects a false citation of 0006 |
| 0013 | KD-HLD-1 (tenant-minting rule enforced in the Go API façade, not the web bundle) |

---

## Reversals recorded in ADRs

| ADR | Reverses (doc prescriptions that no longer hold) |
| :--- | :--- |
| 0013 | `docs/design/2026-08-07-vps-edge-plane-org-provisioning.md` — public Get-started as *the* first-owner path; `docs/ops/2026-08-07-contabo-vps-install.md` — first real owner signs up through `/get-started`; `docs/implementation/2026-08-04-web-ui-ux-plan.md` — "Get started" as primary nav CTA |

---

## How to add an ADR

1. Copy the MADR-lite structure from any file above.
2. Number sequentially `NNNN-kebab-title.md`.
3. Status: `Proposed` → `Accepted` | `Deprecated` | `Superseded by NNNN`.
4. Link from this README index.
5. If it changes a release gate, update the readiness checklist / PRD as needed.

---

## Related docs

| Doc | Path |
| :--- | :--- |
| PRD | [`docs/prd/2026-08-03-syntropy-prd.md`](../prd/2026-08-03-syntropy-prd.md) |
| HLD | [`docs/design/2026-08-03-syntropy-hld-interface-spec.md`](../design/2026-08-03-syntropy-hld-interface-spec.md) |
| Coding standards | [`docs/standards/2026-08-03-coding-standards.md`](../standards/2026-08-03-coding-standards.md) |
| Monorepo conventions | [`docs/standards/2026-08-03-monorepo-conventions.md`](../standards/2026-08-03-monorepo-conventions.md) |
| Phase 0 readiness | [`docs/implementation/2026-08-03-readiness-checklist.md`](../implementation/2026-08-03-readiness-checklist.md) |
