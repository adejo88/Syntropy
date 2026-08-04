# ADR 0004: RADIUS-first hybrid AAA (public Auth/Acct, CoA over WireGuard)

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-03 |
| **Deciders** | Network / Architecture |
| **Related** | PRD §6.3, §10; KD-HLD-4, KD-HLD-6, KD-HLD-14, KD-HLD-16, KD-HLD-19 |

---

## Context

MikroTik NAS devices at Nigerian edges are often behind **CGNAT** (5G, Starlink, some fiber). They can **initiate** outbound UDP to a cloud FreeRADIUS endpoint but cannot reliably accept **inbound** CoA/DM or management from the public internet.

Login reliability for busy Hotspot/PPPoE sites favors classic RADIUS Auth/Acct. Mid-session changes (grace→paid upgrade, revoke) need CoA without depending on a public NAS IP.

---

## Decision

### Hybrid AAA (normative) — KD-HLD-14

| Traffic | Path | Public edge? |
| :--- | :--- | :--- |
| RADIUS **Access** (UDP **1812**) | NAS → FreeRADIUS | **Yes** |
| RADIUS **Accounting** (UDP **1813**) | NAS → FreeRADIUS | **Yes** |
| RADIUS **CoA/DM** (UDP **1700**) | Hub-agent → NAS **over WireGuard** | **No** |

### Mode default

1. **R1 RADIUS** is the default enforcement mode for multi-router / busy sites (KD-HLD-4).
2. **S1 Socket** (RouterOS API over WG) is opt-in for micro sites; after Phase 4 as full product path.
3. FreeRADIUS SQL tables are written only by **workers/fleet** (KD-HLD-12), not by the UI.
4. CoA is sent by **hub-agent** over WG; workers invoke hub-agent — **not** from the public API process on the request path (KD-HLD-6, KD-HLD-8).
5. Under CGNAT, FreeRADIUS client matching uses **catch-all + org-scoped packet secret + required NAS-Identifier** (KD-HLD-19, KD-HLD-16) — not source-IP alone.
6. Future “Auth/Acct only over WG” hard mode is **out of Phase 1** (HLD-OQ-7).

---

## Consequences

**Positive**

- NAS behind CGNAT can authenticate/account without inbound ports.
- CoA/DM still works for upgrade/revoke via reverse tunnel.
- Scales to multi-router orgs better than pure socket mode.

**Negative / tradeoffs**

- Public UDP 1812/1813 exposure requires capacity planning, rate limits, and optional later IP allowlists.
- Shared CGNAT egress IPs force NAS-Identifier discipline in bootstrap.
- Two planes (public Auth/Acct + WG CoA) must stay configured consistently in `.rsc` bootstrap.

**Follow-ups**

- Lab: MikroTik Hotspot Auth + Acct to public FR; CoA from hub WG IP only.
- Bootstrap Appendix A: walled garden, RADIUS client, NAS-Identifier, CoA accept from hub.
