# ADR 0007: WireGuard reverse tunnels for CGNAT fleet + CoA

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-03 |
| **Deciders** | Network / Architecture |
| **Related** | PRD G4, FR-FLT-*; KD-HLD-6, KD-HLD-7, KD-HLD-8 |

---

## Context

Many MikroTik routers cannot accept inbound management or CoA from the public internet because of CGNAT or operator firewall policy. Syntropy still needs:

- Online/offline visibility (`last_handshake_at`)
- Bootstrap and secret delivery model
- CoA/DM for grace upgrade and revoke
- Optional RouterOS API for socket mode

User internet traffic must **not** hairpin through the Syntropy cloud (security and cost).

---

## Decision

1. Each router establishes a **WireGuard reverse tunnel** to a cloud **WG hub** (public UDP **51820**).
2. WireGuard is **management plane only** — not customer data plane (KD-HLD-7).
3. **Hub-agent** owns peer desired state **and CoA egress** over the tunnel (KD-HLD-8).
4. CoA/DM: C-WRK → hub-agent (mTLS) → RADIUS CoA UDP 1700 **over WG** to NAS (KD-HLD-6).
5. RouterOS API (TCP 8728/8729) for socket mode rides WG; **not** public.
6. Go API generates peer config + MikroTik `.rsc` bootstrap; one-time secrets display rules per HLD Appendix A.
7. Tunnel health: handshake monitoring; owner alert when stale (target &lt; 2 min detection).
8. Hub must **not** terminate or route end-user internet traffic.

---

## Consequences

**Positive**

- Fleet works on CGNAT last-mile realities.
- Single control path for peers + CoA.
- Clear security boundary: mgmt tunnel ≠ user traffic.

**Negative / tradeoffs**

- Extra cloud component (hub + hub-agent) to operate and secure.
- Tunnel flaps require Session-Timeout + provision retry design.
- Key management and re-bootstrap/rotation procedures required.

**Follow-ups**

- Hub-agent HTTP mTLS from API/worker network only (HLD-OQ-1 frozen).
- Metrics: peers online, handshake age, CoA success rate.
- Lab: NAS behind simulated CGNAT; CoA upgrade path green.
