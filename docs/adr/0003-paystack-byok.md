# ADR 0003: Paystack BYOK (tenant-owned keys)

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-03 |
| **Deciders** | Product / Engineering / Security |
| **Related** | PRD FR-PAY-*, NFR-SEC-*; KD-HLD-9; non-goal: payment aggregation |

---

## Context

Nigerian WISPs already use (or can open) Paystack merchant accounts with their own KYC and settlement. Platform-level aggregation would make Syntropy a funds intermediary, raising regulatory, custody, and dispute burden.

Paystack delivers webhooks at-least-once; multi-tenant SaaS must isolate secrets and verify signatures per tenant.

---

## Decision

1. **Bring Your Own Key (BYOK):** each Organization stores its own Paystack **public** and **secret** keys.
2. Syntropy **does not** hold customer funds or act as payment aggregator; settlement and merchant KYC stay with the operator’s Paystack account.
3. Checkout init and secret API calls run **only in the Go API** using the tenant secret.
4. Next.js uses **public key / checkout UX only** — never the secret.
5. Per-org webhook path token + **HMAC-SHA512** (`x-paystack-signature`) with **that org’s secret** (KD-HLD-9).
6. Secrets at rest: **KMS envelope encryption**; secret never re-displayed in plaintext after save.
7. Amounts always **int64 kobo**, currency NGN.

---

## Consequences

**Positive**

- Lower regulatory/custody risk for Syntropy.
- Operators keep existing Paystack relationships and payouts.
- Blast radius of a leaked platform key is reduced (tenant isolation still critical).

**Negative / tradeoffs**

- Onboarding requires each WISP to paste keys and configure webhook URL to Syntropy.
- Platform cannot “fix” misconfigured tenant keys without support tooling (manual verify API is P1).
- Multi-tenant webhook routing and secret rotation must be carefully implemented.

**Follow-ups**

- Credential APIs: `PUT` paystack keys; webhook URL shown in admin.
- Support: manual Paystack verify endpoint (FR-PAY-09).
- Never log raw secrets; audit log on credential update.
