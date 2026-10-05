# ADR 0014: Hotspot PAP over the open LAN is an accepted risk with named compensating controls

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-10-04 |
| **Deciders** | Product / Platform / Security |
| **Related** | ADR 0004 (RADIUS-first hybrid AAA); ADR 0012 (voucher code is not an AAA secret); `docs/audits/2026-09-26-routeros-hotspot-best-practices.md` (F11, F12); `docs/audits/2026-10-04-router-bootstrap-best-practices-audit.md` (M7/MT-08); `docs/implementation/2026-10-04-router-bootstrap-remediation-plan.md` (RB-14) |

---

## Context

The MikroTik hotspot profile ships `login-by=http-pap,cookie,mac-cookie[,mac]` (`rsc.go`).
With `http-pap`, the splash page POSTs the user's credentials from the browser to the
router's hotspot HTTP listener **in cleartext over the open guest LAN** — sniffable by
anyone in RF range. The 2026-09-26 audit raised this as F11 and gave three options:
hotspot HTTPS login (certificate for `login.hotspot`/`10.10.0.1` is awkward for public
CAs), portal-driven RADIUS auth (upstream design change), or explicit acceptance.

What changed since the audit is **what PAP now carries**. Before ADR 0012 the sniffable
credential was the printed voucher code — a redeem-lookup secret. ADR 0012 made provisioning
mint a random per-entitlement RADIUS password, so the on-air credential is now a live,
high-entropy, expiry-bounded credential that authenticates directly against RADIUS. F11's
severity therefore *moved*, and the decision had to be made deliberately rather than
inherited.

Second question in the same envelope: `RadiusOverWG` (RADIUS client `src-address` bound to
the tunnel IP) remains opt-in. With it true but the RADIUS host left as a public FQDN, the
socket still leaves via WAN and breaks — the known footgun; the API emits a warning today
(`service.go`) but nothing recorded when each posture is legitimate.

## Decision

1. **Option 3 of F11 is accepted — with named compensating controls.** `http-pap` over the
   open LAN stays the login path for this product generation. The credential that can be
   sniffed buys exactly one bounded session at one NAS, because the compensating controls
   are already structural:
   - the AAA secret is **random per entitlement** (ADR 0012), never the printed code;
   - **NAS-Identifier binding** (`radcheck` check item) confines it to one router;
   - **Simultaneous-Use** and the router-side `shared-users` profiles (HP-15/MT-04) bound
     concurrency even under RADIUS outage;
   - **expiry + data caps + CoA revocation** bound lifetime, and revocation is immediate
     (CoA over the WG plane);
   - mac-cookie/cookie lifetimes (1d) and the portal being the only credential *surface*
     keep the window short.
   The residual risk — an on-path RF observer capturing one live session credential during
   its validity — is documented in the threat model and accepted for the venue-Wi-Fi market
   this product serves.

2. **The direction of travel (option 2) is recorded, not scheduled:** the portal should
   eventually perform the RADIUS Access-Request itself (server-side, over TLS) and hand the
   router a one-time session token, removing PAP from the air entirely. It is a portal +
   RADIUS-writer design change with an accounting seam; it lands as a future workstream
   with its own ADR, not opportunistically.

3. **RadiusOverWG posture:** public Auth/Acct remains the default (KD-HLD-14 hybrid AAA;
   CoA already arrives only over WG). `RadiusOverWG=true` is legitimate **only** when the
   RADIUS host is the hub's *tunnel-side* address; the API keeps emitting the CRITICAL
   warning when the two disagree. RadSec (RADIUS/TLS) is the conformant long-term shape and
   is out of scope here.

4. **Hotspot HTTPS login (F11 option 1) is rejected** for now: a publicly-trusted
   certificate for `login.hotspot` / a gateway IP is operationally awkward, and the CNA
   flow already terminates TLS on the Gate portal — the credential *entry* surface is
   already encrypted; only the router POST is not.

## Consequences

- The bootstrap keeps `login-by=http-pap,cookie,mac-cookie[,mac]`; the threat-model text
  above is the honest description operators are given.
- The 2026-09-26 F11 finding is closed as **accepted risk**; F12 is closed as **accepted
  posture with documented warning** (secret ≥ 32 random bytes, KMS-sealed, per-org).
- The compensating controls are load-bearing: any change that loosens NAS binding,
  Simultaneous-Use, per-entitlement secrets, or CoA revocation re-opens this decision.
- Option 2 (portal-driven auth) stays on the roadmap; its landing supersedes this ADR.

## Verification

- `login-by` emission: `rsc.go` hotspot profile block (v10.1).
- Compensating controls: `radiuswriter/provision.go` (per-entitlement password,
  NAS-Identifier check item, Simultaneous-Use), `tether.go` (router-side profiles),
  `acctsync` + outbox CoA sweep (revocation).
- Warning emission: `fleet/service.go` `Bootstrap()` (RadiusOverWG mismatch).
