# ADR 0012: Voucher code redeems, it does not authenticate

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-10-03 |
| **Deciders** | Product / Network / Engineering |
| **Related** | AAA-03 (`docs/audits/2026-10-03-voucher-generation-radius-aaa-audit.md`); ADR 0004, ADR 0006; security design checklist items at `docs/design/2026-08-03-syntropy-security-design.md:580-581` |

---

## Context

Since the first hotspot build, provisioning derived the RADIUS secret from the printed
voucher code: `radiuswriter/provision.go` set `password = snapshotVoucherCode(snap)` and
wrote it as `Cleartext-Password`. The code therefore did double duty — it redeemed a
package **and** authenticated the session for the whole validity window.

That made the paper ticket a live credential. A spent, photographed, or discarded code kept
working at the NAS until the entitlement expired, and `resumeRedeemed`
(`agents/service.go`) re-bound whatever MAC presented it, so a single-use code on someone
else's phone bought access a second time. Measured on dev before this ADR: one fully
redeemed single-use code resumed with `restored: true` from four different MACs.

The security design never intended this. Its Phase 1 checklist still has
`` `e_<uuid>` + random password `` unchecked, and its asset table classifies voucher codes
as "Memory/print once; hash at rest" — a classification that stops meaning anything once
the same bytes are re-materialised as the AAA secret.

`docs/audits/2026-09-26-routeros-hotspot-best-practices.md:341` claims "Per ADR 0006 the
code is display/restore only — never the AAA key." **ADR 0006 does not say that** and never
discusses password derivation. That citation is wrong; this ADR is the actual decision, and
the real prior authority was the security-design checklist above.

Two things constrained the options:

- MikroTik hotspot login supports `http-pap`, `http-chap`, cookie and mac — **no EAP, no
  MS-CHAP**. We pin `login-by=http-pap,cookie,mac-cookie` (`fleet/rsc.go:398`).
- Both the portal reveal and the attendant-with-a-ticket flow need a secret a human can
  read out. Socket-mode provisioning also pushes the password to the RouterOS API.

So we can decouple the code from the AAA secret without touching storage format, but we
cannot stop storing it in a form that is recoverable while those flows exist.

---

## Decision

1. **The voucher code is redeem-only.** Provisioning mints a random 16-character password
   (base64url alphabet, ≈96 bits) per entitlement and writes *that* as
   `Cleartext-Password`. `snapshotVoucherCode` is deleted; no code path derives an AAA
   secret from a voucher code again.
2. **Mint once, reuse forever.** Before generating, provisioning reads the existing
   `Cleartext-Password` for that `e_<uuid>` username from `radcheck` and reuses it. Renewal,
   upgrade, or a re-provision after `radcheck` was wiped must never rotate credentials the
   customer already holds.
3. **Responses carry the provisioned secret, never the code.** `RedeemVoucher`,
   `resumeMatchingGrant` and `resumeRedeemed` stopped returning the normalised code as
   `out.Password`. Each now reads the stored `Cleartext-Password` back for its username —
   the same lookup `RevealHotspotLogin` already performed, so no second reveal path exists —
   and sets `Ready` only when that read succeeds. A resume whose `radcheck` row is gone
   returns not-Ready and reveals nothing.
4. **A spent ticket is bound to its device.** `resumeRedeemed` now refuses a MAC different
   from the one the entitlement already claimed (`MACBindingAllowsResume`). An empty value
   on either side means "no device learned yet" and neither claims nor loses the binding.
   Recovery on a changed device stays on the restore-token path (ADR 0006 §2, §4).
5. **Cleartext-at-rest is ratified for now, not defended.** PAP does not require it — the
   FreeRADIUS FAQ notes the advantage of PAP is that the verifier need not hold plaintext.
   Holding it is our product choice, forced by re-reveal and socket-mode provisioning.
   Moving to a hashed verifier secret is a separate decision (audit D3 option (c)) and is
   explicitly **not** made here.

---

## Consequences

**Positive**

- A leaked or brute-forced code cannot log in at the NAS; it can only consume a redemption,
  which is rate limited (AAA-04).
- `radpostauth` and any RADIUS-side logging no longer capture cash-equivalent printed codes.
- The two resume paths agree on device binding, and that agreement is unit-tested.
- The security-design checklist item is now actually true rather than aspirational.

**Negative / tradeoffs**

- The password a customer sees is now random, so it must be **revealed** (portal, attendant,
  or socket push). It cannot be read off the printed ticket, which is a support-script
  change: the ticket is a coupon, not a credential.
- A device-mismatch 403 is a `ErrForbidden`, and `redeemFailed` counts authorisation
  failures toward the **per-code** backoff budget. Someone repeatedly presenting a lost
  ticket from new devices can throttle that code for up to an hour. Accepted: it is the
  same budget an attacker guessing that code would hit.
- Reusing the stored secret means a `radcheck` row edited or deleted out-of-band changes
  what the next provision generates. There is no migration for sessions already issued
  under code-as-password; those expire on their own.

**Verification (live, dev, 2026-10-03)**

- `radclient auth` for `e_b51ab9ee…` with the provisioned random password →
  **Access-Accept**; with the printed code `AAAUD-IT03X` → **Access-Reject**.
  (Note: the request must carry `NAS-Identifier = syn-devtest-01`, because provisioning
  writes that as a `==` check item.)
- Same MAC re-presenting the spent code → `restored: true`, `ready: true`, password field
  holds the provisioned secret and differs from the code.
- Different MAC → `403 AUTH_FORBIDDEN`.

---

## Follow-ups

- Tests: `agents/voucher_resume_test.go` (`TestMACBindingAllowsResume`); audit trail in
  `docs/audits/2026-10-03-voucher-generation-radius-aaa-audit.md` §AAA-03.
- Decision to record separately if taken: D3 option (c) — hashed verifier secret, dropping
  re-reveal and socket-mode reveal.
- Admin/attendant copy should say "show this code to buy time; your login is revealed after
  you redeem".
