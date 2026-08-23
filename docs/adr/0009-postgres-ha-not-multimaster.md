# ADR 0009: PostgreSQL HA is primary + standby, not multi-master

| Field | Value |
| :--- | :--- |
| **Status** | Accepted |
| **Date** | 2026-08-22 |
| **Deciders** | Network / Architecture |
| **Related** | ADR 0004, KD-HLD-12 (FreeRADIUS SQL), deploy/compose |

---

## Context

Carrier-grade AAA requirements asked for an “Active-Active PostgreSQL cluster with Master-Secondary replication.” FreeRADIUS `radacct` is write-hot (Accounting-Start/Interim/Stop per session). Unique `acctuniqueid` and open-session rows (`acctstoptime IS NULL`) are the source of truth for Simultaneous-Use.

True multi-master (BDR, Citus write-anywhere, two primaries) would split-brain accounting and break `simul_count_query`.

The default Syntropy deploy is a single VPS with one `postgres:16` container.

## Decision

1. **One primary.** All FreeRADIUS SQL writes (`radacct`, `radpostauth`) and Core DML go to a single primary.
2. **HA shape:** streaming replica (synchronous if RPO=0 is required) + automatic failover (managed Postgres Multi-AZ, CloudNativePG, or Patroni on dedicated VMs). Not Citus/BDR multi-master.
3. **Connection pooling:** FreeRADIUS uses its own `sql.pool` (`start=10`, `max=32`) **directly to the primary**. API/worker may use transaction-mode PgBouncer (compose profile `ha`).
4. **Single-VPS compose stays one Postgres.** `docker-compose.ha.yml` is an optional overlay, not a hidden Patroni cluster.

## Consequences

**Positive**

- Session uniqueness and quota counters stay correct.
- Failover runbook: point FR + API at the new primary; NAS clients already match `0.0.0.0/0`.
- Local Bypass (ADR 0010) covers the RADIUS/DB window.

**Negative**

- Writes do not scale horizontally on the database. Scale FR processes and the SQL pool first.
- A replica overlay without Patroni is not automatic failover.

**Follow-ups**

- Production multi-node: managed Postgres or Patroni, not this repo’s default compose.
