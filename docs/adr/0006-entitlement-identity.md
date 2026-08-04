# ADR 0006: Entitlement UUID as access identity

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-03 |
| **Deciders** | Product / Network / Engineering |
| **Related** | PRD FR-ENT-*, G7; KD-HLD-11, KD-HLD-15 |

---

## Context

Modern mobile OSes **randomize MACs**. If access identity is the MAC address, users lose paid sessions when they rejoin WiFi or change browsers. Operators need restore flows (token + optional phone OTP) without free permanent access.

Hotspot Phase 1 must deliver payment → usable access within seconds (p95 ≤ 10s) with an implementable MikroTik login path.

---

## Decision

1. **Entitlement** is the access identity: server-side UUID right to access for time/data/rate window (KD-HLD-11).
2. **MAC is a session binding only**, not the durable identity.
3. RADIUS / Hotspot username form: `e_<uuid>` (and PPPoE namespaced accounts per HLD/redesign).
4. **Restore token** stored **hashed**; portal can re-bind session with token (+ optional phone OTP).
5. Hotspot Phase 1 login: username/password via portal → NAS HTTP form; **shared handoff** for paid / grace / voucher / restore via `GET .../hotspot_login` (KD-HLD-15).
6. MAC-auth-only login is **not** Phase 1 (optional later).
7. Absolute **Session-Timeout** on NAS ensures offline enforcement if tunnel drops.
8. Entitlement status transitions are explicit; revoke is irreversible except by new grant.

---

## Consequences

**Positive**

- Survives MAC randomization and browser loss.
- One FE contract for credential handoff across grant types.
- Aligns FreeRADIUS multi-tenancy with globally unique usernames.

**Negative / tradeoffs**

- Portal must complete handoff UX carefully on captive browsers.
- Restore UX and SMS/OTP cost need rate limits (abuse).
- Support training: “MAC is not the account.”

**Follow-ups**

- FR-ENT tests: restore after MAC change; no double redeem.
- Admin: list/revoke/extend entitlements; audit revoke.
