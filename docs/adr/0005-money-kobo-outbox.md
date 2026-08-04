# ADR 0005: Money as int64 kobo + transactional outbox

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-03 |
| **Deciders** | Engineering / Product |
| **Related** | PRD G5, FR-PAY-*, NFR-REL-01/02; KD-HLD-5, KD-HLD-10, KD-HLD-18 |

---

## Context

Syntropy’s core promise is **zero monetary leakage**: payment success must become access without double-grant, double-debit, or float rounding. Paystack webhooks are **at-least-once**. Agent wallets must never go negative under concurrency.

Heavy work (RADIUS provision, SMS, CoA) must not block webhook ACK latency (target p95 ≤ 500ms).

---

## Decision

### Money representation (KD-HLD-10)

1. All NGN amounts are **`int64` kobo** (100 kobo = ₦1).
2. JSON/API fields use `*_kobo` naming.
3. PaymentIntent stores an **immutable package price/duration snapshot** at creation.
4. No `float` for ledgers, package prices, wallet balances, or Paystack amount mapping.

### Reliability (KD-HLD-5)

5. Webhook handler: verify HMAC → **idempotent** payment insert / state transition → **enqueue outbox in the same DB transaction** → ACK quickly.
6. Workers claim outbox rows and perform side effects: `provision`, `upgrade`, `revoke`, `send_sms`, `send_whatsapp`, `send_telegram`, `coa_disconnect`.
7. Consumers are **idempotent** (payment insert by Paystack transaction id; provision by entitlement/event keys).

### Wallets (KD-HLD-18)

8. Agent wallet = **append-only ledger** + **atomic balance** update; balance ≥ 0 enforced in DB and application.
9. Money-mutating POSTs use **Idempotency-Key**.

---

## Consequences

**Positive**

- Deterministic money math; no IEEE float surprises.
- Webhook retries do not double-provision when idempotency holds.
- Side effects retryable without holding Paystack’s HTTP connection.
- Clear audit trail via ledger + outbox.

**Negative / tradeoffs**

- Display layer must format kobo → ₦ for humans.
- Outbox lag becomes an SLO (monitor; alert).
- Developers must learn “never mutate money without ledger/outbox patterns.”

**Follow-ups**

- Unit tests: concurrent wallet debit; webhook replay fixtures.
- Metrics: outbox lag, provision latency (payment → entitlement active p95 ≤ 10s).
