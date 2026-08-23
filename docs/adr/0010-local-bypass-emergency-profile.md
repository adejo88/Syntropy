# ADR 0010: Constrained 10-minute emergency access (not type=bypassed)

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-22 |
| **Deciders** | Network / Architecture |
| **Related** | ADR 0004, fleet `.rsc` bootstrap |

---

## Context

Carrier-grade requirements asked MikroTik to grant a 10-minute “Local Bypass” if RADIUS or the database is unreachable, so venues are not dark during a VPS outage.

Syntropy bootstrap **deletes** `/ip hotspot ip-binding type=bypassed`. That binding is unrestricted internet and is a classic free-wifi hole.

Paid and voucher users get internet via RADIUS Access-Accept (`Mikrotik-Rate-Limit` + `Session-Timeout`) and a PAP POST to `link-login`. Emergency access must not replace that path.

## Decision

On RADIUS unreachability (probe timeout, not Access-Reject):

1. Enable Hotspot **trial** on profile `syntropy-profile` with `trial-uptime=10m` and `trial-user-profile=syn-emergency`.
2. `syn-emergency` is `session-timeout=10m`, `rate-limit=256k/256k`, `shared-users=1`, `idle-timeout=2m`.
3. Scheduler `syn-radius-watch` every 30s: `/radius test` with a bogus user. **Reject ⇒ AAA is up. Timeout ⇒ down.** Netwatch on the RADIUS host is a fallback if `/radius test` is missing.
4. When AAA recovers, `trial-uptime=0s`.
5. **Never** `/ip hotspot ip-binding add type=bypassed`. Existing remove-bypassed bindings stay.

## Consequences

**Positive**

- A VPS/RADIUS outage still offers a time-boxed, rate-limited window.
- Abuse via RADIUS UDP flood is capped at 256k/10m, not open internet.

**Negative**

- Trial UI may appear to clients during an outage (MikroTik trial button / auto trial).
- ICMP netwatch can false-trigger if the host filters ping but RADIUS UDP still works; `/radius test` is preferred.

**Follow-ups**

- Lab: stop FreeRADIUS, confirm trial profile, restore, confirm trial off.
