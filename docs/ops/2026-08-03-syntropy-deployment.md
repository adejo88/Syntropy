# Deployment & Environments — Syntropy

| Field | Value |
| :--- | :--- |
| **Document type** | Deployment & Environments (SDLC / Ops) |
| **Product** | Syntropy |
| **Version** | `1.0.0` |
| **Status** | Draft for engineering kickoff |
| **Date** | 2026-08-03 |
| **Primary requirements** | `docs/prd/2026-08-03-syntropy-prd.md` (v1.0.0) |
| **Topology authority** | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` (v1.2.0) §6 |
| **Stack** | Go Chi API, Next.js, PostgreSQL, FreeRADIUS, WireGuard, MikroTik, Paystack BYOK, Termii |

**Audience:** DevOps, platform, backend, network/AAA. No real secrets in this document — names and shapes only.

---

## 1. Environments

| Environment | Purpose | Data | Paystack | Public edge |
| :--- | :--- | :--- | :--- | :--- |
| **local** | Developer inner loop | Disposable PG | Mocks or personal test keys | localhost / hosts file |
| **lab** | AAA hardware/CHR integration | Lab seed org | Test keys | Lab IPs; may use `LAB_SINGLE_RADIUS_SECRET` |
| **staging** | Pre-prod SaaS; persona demos | Anonymized / synthetic | Org **test** keys only | Staging hostnames |
| **production SaaS** | Multi-tenant Syntropy cloud | Live customer | Org **live** keys BYOK | `*.syntropy.io` |
| **self-host** | Single-tenant operator install | Operator-owned | Operator’s keys | Operator DNS |

### 1.1 Environment rules

| Rule | Detail |
| :--- | :--- |
| Isolation | Separate PG instances (or DBs) per env; no shared FR secrets across prod tenants without HLD isolation model |
| Secrets | KMS/Vault (SaaS); env + local KMS interface (self-host) |
| Migrations | Forward-only; apply before app roll |
| Feature flags | Prefer flags for risky Phase 2–4 paths (grace, socket, PPPoE) |
| Lab flag | `LAB_SINGLE_RADIUS_SECRET=1` **forbidden** on multi-tenant production |

---

## 2. Topology (from HLD)

### 2.1 Components

| ID | Component | Role |
| :--- | :--- | :--- |
| **C-WEB** | Next.js | Portal (`wifi`), admin+agent (`app`) |
| **C-API** | Go Chi API | Sole service façade; webhooks |
| **C-WRK** | Workers | Outbox, grace sweeper, acct sync, tunnel health, comms |
| **C-PG** | PostgreSQL 16 + PgBouncer (SaaS) | App domain + FreeRADIUS SQL |
| **C-FR** | FreeRADIUS | Auth 1812 / Acct 1813 public UDP |
| **C-HUB** | WireGuard hub + hub-agent | Peers; CoA/DM egress over WG |
| **C-NAS** | MikroTik fleet | Hotspot / PPPoE; RADIUS client; WG client |

### 2.2 SaaS logical topology

```
Public edge
  HTTPS LB → Next.js (C-WEB)
  HTTPS LB → Go API (C-API)   [api + Paystack webhooks]
  UDP 1812/1813 → FreeRADIUS (C-FR)
  UDP 51820 → WireGuard hub (C-HUB)

App tier
  C-API ──► PgBouncer ──► PostgreSQL 16
  C-WRK ──► PgBouncer
  C-FR  ──► PostgreSQL (SQL module)
  C-API / C-WRK ──mTLS──► hub-agent (IF-API-WG)
  C-API ──► Paystack, KMS
  C-WRK ──► Termii, WhatsApp, Telegram

Edge
  MikroTik ──RADIUS Auth/Acct──► C-FR
  MikroTik ──WG reverse──► C-HUB
  hub-agent ──CoA UDP 1700 over WG──► MikroTik
```

User internet traffic does **not** transit Syntropy cloud (data plane stays on NAS uplink).

### 2.3 Self-host collapse

Single VM or small compose stack may co-locate API, workers, web, PG, FR, WG hub. **API boundary remains** (Next.js never opens PG/RADIUS/Paystack secret). RADIUS UDP and WG UDP still need explicit host/port exposure.

---

## 3. Ports allowlist (normative)

| Port | Proto | Service | Public? | Source |
| :--- | :--- | :--- | :--- | :--- |
| **443** | TCP | API + web + webhooks | **Yes** | Internet |
| **1812** | UDP | FreeRADIUS Access | **Yes** | NAS fleets |
| **1813** | UDP | FreeRADIUS Accounting | **Yes** | NAS fleets |
| **51820** | UDP | WireGuard hub | **Yes** | NAS fleets |
| 5432 | TCP | PostgreSQL | **No** | App/FR only (prefer PgBouncer 6432 internal) |
| hub-agent HTTPS | TCP | IF-API-WG | **No** | API/worker network mTLS |
| 8728/8729 | TCP | RouterOS API | **No** | Over WG only (socket mode) |
| 1700 | UDP | RADIUS CoA/DM to NAS | **No** | From hub WG IP only |

**Do not publish:** PG, hub-agent, CoA to public internet, RouterOS API to public internet.

---

## 4. DNS & TLS (SaaS reference)

### 4.1 Hostnames

| Hostname | Component | Notes |
| :--- | :--- | :--- |
| `api.syntropy.io` | **Core** C-API + webhooks (**Ledger**) | CORS allowlist source for apps |
| `gate.syntropy.io` | **Gate** C-WEB captive portal | Walled garden mandatory |
| `app.syntropy.io` | C-WEB admin + agent + **Pulse** | |
| `radius.syntropy.io` | **Radius** C-FR (or anycast/edge IP) | Bootstrap RADIUS target |
| WG hub | A/AAAA or IP in bootstrap | UDP 51820; not user data |

**Staging suggestion:** `api.staging.syntropy.io`, `gate.staging.syntropy.io`, `app.staging.syntropy.io`, `radius.staging.syntropy.io`.

### 4.2 TLS

| Surface | Requirement |
| :--- | :--- |
| All HTTPS hosts | TLS 1.2+; modern ciphers; HSTS on public hosts |
| Certificates | ACME (Let’s Encrypt / cloud cert manager) or org PKI |
| mTLS hub-agent | Separate internal CA or SPIFFE; not public LE |
| Captive portal | Valid public cert; walled garden includes portal + API + Paystack hosts |
| Self-host | Operator-provided certs or Caddy/Traefik ACME |

### 4.3 CORS (production)

- Allow: `https://gate.syntropy.io`, `https://app.syntropy.io` (+ staging origins)
- Headers: `Authorization`, `Content-Type`, `Idempotency-Key`, `X-Request-Id`
- Credentials: false for Phase 1 Bearer-from-SPA

---

## 5. Config / environment variables catalog

**Convention:** `SYNTROPY_` prefix for app; no plaintext secrets in git. Values below are names only.

### 5.1 Core process

| Variable | Component | Description | Example shape |
| :--- | :--- | :--- | :--- |
| `SYNTROPY_ENV` | all | `local\|lab\|staging\|production` | `staging` |
| `SYNTROPY_HTTP_ADDR` | C-API | Listen address | `:8080` |
| `SYNTROPY_WORKER_ENABLED` | C-WRK / combined | Run workers in process | `true` |
| `SYNTROPY_LOG_LEVEL` | all | `debug\|info\|warn\|error` | `info` |
| `SYNTROPY_LOG_FORMAT` | all | `json\|text` | `json` |
| `SYNTROPY_PUBLIC_API_BASE` | C-API, C-WEB | Public API URL | `https://api.syntropy.io` |
| `SYNTROPY_PUBLIC_PORTAL_BASE` | C-API | Portal links in SMS | `https://gate.syntropy.io` |
| `SYNTROPY_PUBLIC_APP_BASE` | C-API | Admin links | `https://app.syntropy.io` |
| `SYNTROPY_CORS_ORIGINS` | C-API | Comma-separated | `https://app.syntropy.io,...` |

### 5.2 PostgreSQL / PgBouncer

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_DATABASE_URL` | C-API, C-WRK | App DSN (via PgBouncer in SaaS) |
| `SYNTROPY_DATABASE_MIGRATE_URL` | migrate job | Direct PG for migrations (optional) |
| `SYNTROPY_DB_MAX_CONNS` | C-API, C-WRK | Pool max |
| `SYNTROPY_DB_MIN_CONNS` | C-API, C-WRK | Pool min |
| `PGBOUNCER_*` | infra | Pool mode `transaction` recommended for SaaS |

### 5.3 Auth / JWT

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_JWT_SIGNING_KEY` | C-API | HMAC or path to private key material |
| `SYNTROPY_JWT_ISSUER` | C-API | e.g. `syntropy` |
| `SYNTROPY_JWT_ACCESS_TTL` | C-API | e.g. `15m` |
| `SYNTROPY_JWT_REFRESH_TTL` | C-API | if refresh enabled |

### 5.4 KMS / envelope

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_KMS_PROVIDER` | C-API | `aws\|gcp\|vault\|local` |
| `SYNTROPY_KMS_KEY_ID` | C-API | CMK id / Vault key name |
| `SYNTROPY_KMS_LOCAL_MASTER_KEY` | local/self-host only | Dev/local master; **not** for multi-tenant prod |

### 5.5 FreeRADIUS

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_RADIUS_HOST` | bootstrap | Public name for NAS | `radius.syntropy.io` |
| `SYNTROPY_RADIUS_AUTH_PORT` | bootstrap | `1812` |
| `SYNTROPY_RADIUS_ACCT_PORT` | bootstrap | `1813` |
| `SYNTROPY_RADIUS_REQUIRE_KNOWN_NAS_ID` | C-FR config / app | default `true` staging/prod |
| `LAB_SINGLE_RADIUS_SECRET` | lab only | `1` single-bench |

FR SQL credentials live in FreeRADIUS config (DB role limited to rad* + needed reads).

### 5.6 WireGuard / hub-agent

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_WG_HUB_ENDPOINT` | bootstrap | `hub.syntropy.io:51820` or IP |
| `SYNTROPY_WG_HUB_PUBLIC_KEY` | C-API | Hub public key for `.rsc` |
| `SYNTROPY_WG_ADDRESS_POOL` | C-API | e.g. `10.66.0.0/16` |
| `SYNTROPY_WG_KEEPALIVE_SEC` | bootstrap | `25` |
| `SYNTROPY_HUB_AGENT_URL` | C-API, C-WRK | `https://hub-agent.internal:8443` |
| `SYNTROPY_HUB_AGENT_CLIENT_CERT` | C-API, C-WRK | mTLS client cert path |
| `SYNTROPY_HUB_AGENT_CLIENT_KEY` | C-API, C-WRK | mTLS client key path |
| `SYNTROPY_HUB_AGENT_CA` | C-API, C-WRK | Trust CA |
| `SYNTROPY_TUNNEL_STALE_AFTER` | C-WRK | e.g. `2m` for alerts |

### 5.7 Paystack / webhooks

| Variable | Component | Description |
| :--- | :--- | :--- |
| *(per-org)* | DB envelope | `sk_*`, `pk_*`, webhook `pathToken` — **not** global env |
| `SYNTROPY_PAYSTACK_BASE_URL` | C-API | default `https://api.paystack.co` |
| `SYNTROPY_PAYSTACK_HTTP_TIMEOUT` | C-API | e.g. `10s` |

### 5.8 Comms (platform defaults; org overrides encrypted in DB)

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_TERMII_BASE_URL` | C-WRK | Termii API host |
| `SYNTROPY_COMMS_SMS_CHANNEL` | C-WRK | force `dnd` for transactional |

Org Termii/WhatsApp/Telegram secrets: encrypted credentials API, not env, in multi-tenant SaaS.

### 5.9 Workers / outbox

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_OUTBOX_POLL_INTERVAL` | C-WRK | e.g. `1s` |
| `SYNTROPY_OUTBOX_BATCH_SIZE` | C-WRK | e.g. `50` |
| `SYNTROPY_GRACE_SWEEPER_INTERVAL` | C-WRK | e.g. `30s` |
| `SYNTROPY_ACCT_SYNC_INTERVAL` | C-WRK | e.g. `30s` |
| `SYNTROPY_COA_UDP_TIMEOUT` | hub-agent / worker | e.g. `3s` |

### 5.10 Next.js (public only)

| Variable | Component | Description |
| :--- | :--- | :--- |
| `NEXT_PUBLIC_SYNTROPY_API_BASE` | C-WEB | `https://api.syntropy.io` |
| `NEXT_PUBLIC_SYNTROPY_ENV` | C-WEB | display/banner only |

**Forbidden in Next.js:** Paystack secret, DB URL, RADIUS secrets, JWT signing key, KMS master, hub-agent keys.

### 5.11 Observability

| Variable | Component | Description |
| :--- | :--- | :--- |
| `SYNTROPY_OTEL_ENDPOINT` | C-API, C-WRK | optional OTLP |
| `SYNTROPY_METRICS_ADDR` | C-API, C-WRK | Prometheus scrape |
| `SYNTROPY_SENTRY_DSN` | optional | error tracking |

---

## 6. Compose outline (self-host)

Illustrative service list for `deploy/compose/` (PR-30). Default is **one Postgres primary**. HA is primary + standby (ADR 0009), never multi-master. Optional `--profile ha` starts PgBouncer for API/worker; FreeRADIUS keeps a direct SQL pool (`max=32`) to the primary. Failover: retarget FR + API at the new primary; NAS already match `0.0.0.0/0`. During the window, MikroTik trial profile `syn-emergency` offers 10 minutes at 256k/256k (ADR 0010), not `type=bypassed`.

```yaml
# Conceptual outline — implement in deploy/compose/docker-compose.yml
services:
  postgres:
    image: postgres:16
    # volumes: pgdata
    # ports: 127.0.0.1:5432:5432 only if needed

  pgbouncer:           # optional self-host
    # → postgres

  api:
    build: ../../services/api
    # env_file: .env
    # depends_on: postgres
    # command: api (or api+worker split)

  worker:
    build: ../../services/api
    # command: worker
    # depends_on: postgres, hub-agent

  web:
    build: ../../apps/web
    # NEXT_PUBLIC_SYNTROPY_API_BASE

  freeradius:
    # image or build deploy/radius
    # volumes: clients.conf, mods-enabled/sql
    # ports: "1812:1812/udp", "1813:1813/udp"
    # depends_on: postgres

  wireguard-hub:
    # privileged/net admin as required
    # ports: "51820:51820/udp"
    # volumes: wg0.conf or managed by hub-agent

  hub-agent:
    # mTLS listener internal only
    # talks to WG interface for peers + CoA

  caddy:               # or traefik/nginx
    # TLS termination for api/wifi/app hostnames
    # reverse_proxy → api:8080, web:3000
```

**Self-host checklist:**

1. Set env catalog (§5); generate JWT + local KMS key.  
2. Migrate PG; bootstrap first owner.  
3. Open host firewall: 443, 1812/udp, 1813/udp, 51820/udp only.  
4. Point DNS (or `/etc/hosts` lab) at host.  
5. Create org → Paystack test keys → package → router → bootstrap `.rsc`.  
6. Smoke: `/healthz`, `/readyz`, radtest, portal package list.

---

## 7. Backup: RPO / RTO

| Target | Value | Source |
| :--- | :--- | :--- |
| **RPO** (SaaS) | **≤ 24 hours** | PRD §13 / HLD §6.5 |
| **RTO** (SaaS) | **≤ 4 hours** | PRD §13 / HLD §6.5 |

### 7.1 What to back up

| Asset | Method | Notes |
| :--- | :--- | :--- |
| PostgreSQL (app + rad SQL) | Encrypted logical (`pg_dump`) and/or continuous WAL to object storage | **Primary** |
| KMS CMK | Cloud KMS retention; never delete CMK while ciphertext exists | |
| WG hub private key | Secrets manager; encrypted backup | Loss = re-bootstrap all peers |
| FreeRADIUS config | Config-as-code in `deploy/radius` | Recreate from git |
| TLS certs | ACME re-issue | |
| Object assets | If any PDF store | optional |

**Not sufficient alone:** volume snapshots without encryption and restore drills.

### 7.2 Schedule (SaaS default)

| Job | Cadence |
| :--- | :--- |
| Full logical dump | Daily |
| WAL / PITR | Continuous if provider supports (improves RPO) |
| Restore drill | Quarterly minimum; after major schema changes |
| Backup encryption | At rest (SSE-KMS); in transit TLS |

### 7.3 Restore outline

1. Provision empty PG; restore dump (or PITR).  
2. Verify migration version matches app release.  
3. Restore secrets access (KMS IAM).  
4. Start API/workers/FR/hub; verify `/readyz`.  
5. Sample: admin login, one test Access-Request, webhook health.  
6. Communicate RTO clock stop when payments path green.

Self-host operators should document their own backup target; Syntropy ships compose + dump script hooks.

---

## 8. Observability stack recommendation

### 8.1 Minimum (Phase 1)

| Signal | Tooling suggestion | Key series / logs |
| :--- | :--- | :--- |
| Metrics | Prometheus + Grafana (or cloud managed) | webhook count, ACK latency, provision latency, outbox lag, WG peers online, grace grants, wallet errors |
| Logs | Structured JSON → Loki / CloudWatch / ELK | `request_id`, `org_id`, `intent_id` (NFR-OBS-01) |
| Uptime | External HTTP probes | `https://api…/healthz`, portal origin |
| Alerts | Alertmanager / Pager | API 5xx, outbox lag, tunnel stale &lt;2m, PG disk, FR process down |

### 8.2 Recommended Phase 2+

| Signal | Tooling |
| :--- | :--- |
| Traces | OpenTelemetry → Tempo/Jaeger on payment saga (NFR-OBS-03) |
| FR | FreeRADIUS status / auth accept-reject rates |
| Hub-agent | CoA ack/nak/timeout counters |
| Product | Payment success → fulfill histogram (p95 ≤ 10s) |

### 8.3 Golden metrics (dashboard)

1. Webhook ACK p95  
2. Outbox oldest pending age  
3. Provision success rate  
4. Grace unpaid ratio  
5. Peers with stale handshake  
6. API availability SLO burn  

---

## 9. Rollout & rollback

### 9.1 SaaS release train

| Step | Action |
| :--- | :--- |
| 1 | Merge → build immutable images (api, worker, web) tagged git SHA |
| 2 | Staging deploy; migrate; smoke CJ-1/CJ-2 automated + manual |
| 3 | Production: migrate **first** (backward-compatible migrations only for zero-downtime) |
| 4 | Roll workers then API (or canary API); then web |
| 5 | Watch golden metrics 30–60 min |
| 6 | Announce release notes |

### 9.2 Rollback

| Layer | Rollback |
| :--- | :--- |
| App images | Redeploy previous SHA; keep DB compatible |
| Migrations | Prefer expand/contract; **no** blind down-migrate on money tables in prod without plan |
| Feature flags | Disable grace/socket/PPPoE if regression |
| Config | Revert ConfigMap/env revision |
| Bootstrap/RADIUS | Config-as-code revert + FR reload |

### 9.3 Data-plane caution

- Rolling FR: short auth blip; existing sessions hold until Session-Timeout.  
- Hub-agent restart: CoA delayed; Auth/Acct path independent if FR up.  
- Never drop `radcheck`/`radreply` wholesale during deploy.

### 9.4 Self-host

- Document image pin + `compose pull && compose up -d`.  
- Backup before migrate.  
- Rollback: previous images + restore DB only if migration non-compatible.

---

## 10. Capacity notes (design targets)

| Dimension | Phase 1–2 target |
| :--- | :--- |
| API availability | 99.5% monthly |
| Concurrent sessions large site | ≥ 1k design (capacity test Phase 2) |
| WG keepalive | 25s |
| Acct sync | poll 30s; lag p95 ≤ 90s |
| PgBouncer | required SaaS; connection limits documented per deploy |

---

## 11. Security deployment checklist

- [ ] Public ports only 443 / 1812 / 1813 / 51820  
- [ ] PG and hub-agent private  
- [ ] Envelope encryption for org secrets  
- [ ] Webhook path tokens unique per org  
- [ ] No Paystack secrets in Next.js or browser  
- [ ] FR production isolation model (no global shared secret multi-tenant without controls)  
- [ ] Backup encryption + access audit  
- [ ] NDPR-aware log retention for MAC/phone  

---

## 12. Related documents

| Doc | Path |
| :--- | :--- |
| PRD | `docs/prd/2026-08-03-syntropy-prd.md` |
| HLD | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` |
| Test strategy | `docs/test/2026-08-03-syntropy-test-strategy.md` |
| Runbook | `docs/ops/2026-08-03-syntropy-runbook-skeleton.md` |
| Implementation plan | `docs/implementation/2026-08-03-syntropy-implementation-plan.md` |

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial deployment guide from PRD + HLD topology |

---

*End of Deployment & Environments — Syntropy v1.0.0*
