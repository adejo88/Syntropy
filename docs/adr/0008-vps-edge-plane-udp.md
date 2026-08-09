# ADR 0008: Single-VPS platform (UDP edge + decoupled org signup)

| Field | Value |
| :--- | :--- |
| **Status** | Accepted (MVP) |
| **Date** | 2026-08-07 |
| **Deciders** | Architecture / Product |
| **Related** | ADR 0007, [Single-VPS design](../design/2026-08-07-vps-edge-plane-org-provisioning.md), Gemini edge-decouple critique |

---

## Context

Syntropy needs WireGuard (UDP), FreeRADIUS (UDP), and CoA. Railway cannot host UDP fleets. Org signup must not mount docker.sock or run host install from the HTTP API (security + multi-tenant correctness).

## Decision (MVP)

1. **Platform deploy (ops):** `./deploy/vps/deploy.sh user@vps` deploys Docker **core + edge** on one Contabo Ubuntu box. Host WireGuard is **already installed** natively; deploy **verifies** (optional `--install-wg`).
2. **Org create (app):** DB-only — user, org, KMS RADIUS secret, `org_network_profiles` from **platform environment**. **No** `docker compose` from API.
3. **Router onboard:** Peer IPAM, hub-agent upsert → host `wg set`, FreeRADIUS `nas`, `.rsc` from inventory.
4. **No seed organization** unless lab env set.
5. Bootstrap requires ready inventory unless lab fallback flag.

## Consequences

**Positive:** Secure control plane; shared multi-tenant edge; fast signup; reproducible VPS deploy.  
**Negative:** Edge must be up before routers work; single-host capacity until scale-out.
