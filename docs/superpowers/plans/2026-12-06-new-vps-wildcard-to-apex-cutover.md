# New VPS Greenfield Production (Wildcard → Apex) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Wipe `173.212.201.114` to empty, deploy a **brand-new** single-host production Syntropy (no data or secret import from OpenShip), seed **only** org admin `adejo88@gmail.com` on workspace **Syntropy Platform** (no demo sites, routers, packages, vouchers, or extra orgs), serve it on `app.syntropy.com.ng` + `platform.syntropy.com.ng` first, then make switching the public apex to `syntropy.com.ng` a pure env + DNS change.

**Architecture:** This is a greenfield production system. Generate fresh KMS, JWT, RADIUS, Postgres passwords, and WireGuard hub keys on the new box. Do not copy OpenShip databases, env files, or hub keys. After deploy, run `first-admin` once for `adejo88@gmail.com` / `Syntropy Platform` and stop — that is the only seeded tenant data. Live OpenShip on `169.58.144.247` (apex + `admin.syntropy.com.ng`) stays untouched until Mode B. Pre-cutover names are `app.syntropy.com.ng` and `platform.syntropy.com.ng` (explicit A records overriding any `*.syntropy.com.ng` wildcard). Compose/Caddy use explicit tenant/admin host lists so Mode A → Mode B is env + DNS only.

**Tech Stack:** Ubuntu VPS, Docker Compose single-host (`deploy/single-host`), Caddy 2, Postgres 16, FreeRADIUS, WireGuard + hub-agent, Go API/worker, Next.js web, Contabo firewall + UFW, DNS for `syntropy.com` and later `syntropy.com.ng`.

---

## Agent prompt (paste to execute this plan)

```text
You are a senior DevOps engineer executing docs/superpowers/plans/2026-12-06-new-vps-wildcard-to-apex-cutover.md for the Syntropy monorepo.

Context:
- NEW production VPS: 173.212.201.114 — this is a clean/greenfield system.
- Wipe it empty first, then deploy fresh with newly generated secrets.
- There is NO import, restore, or secret carry-over from OpenShip / 169.58.144.247.
- Seed ONLY: first-admin adejo88@gmail.com with workspace "Syntropy Platform". Nothing else (no demo sites, routers, packages, vouchers, activation codes, or second orgs).
- Pre-cutover public names: app.syntropy.com.ng + platform.syntropy.com.ng → 173.212.201.114
- Later apex mode: syntropy.com.ng (+ www) and admin.syntropy.com.ng → 173.212.201.114
- Live OpenShip syntropy.com.ng / admin.syntropy.com.ng on 169.58.144.247 must not be modified, stopped, or migrated by this plan until Mode B.
- Jengre / AURIX on the old Contabo box are out of scope.

Hard rules:
1. Do not dump, scp, restore, or merge any OpenShip Postgres data.
2. Do not copy OpenShip .env, KMS, RADIUS, JWT, or WireGuard keys onto the new VPS.
3. Do not flip syntropy.com.ng DNS until Mode A is proven and the operator explicitly approves Mode B.
4. Confirm every destructive wipe step with the human operator before running it.
5. Prefer deploy/single-host host lists so Mode A → Mode B is env + DNS only.
6. After wipe+deploy, seed only adejo88@gmail.com / Syntropy Platform via first-admin; do not create test orgs or demo fleet data.
7. Record evidence (curl, dig, docker ps, wg show, healthz, SQL row counts) after each phase.
8. Follow the plan task-by-task; do not invent a second deploy path.

Start at Task 0 and stop for operator approval at every gate marked APPROVAL REQUIRED.
```

---

## Inventory (source of truth)

| Item | Value |
| :--- | :--- |
| New production IP | `173.212.201.114` |
| Old OpenShip (leave alone) | `169.58.144.247` — `syntropy.com.ng` (separate system; not a migration source) |
| Pre-cutover hostnames | `app.syntropy.com.ng`, `platform.syntropy.com.ng` |
| Post-cutover hostnames | `syntropy.com.ng`, `www.syntropy.com.ng`, `admin.syntropy.com.ng` |
| Deploy path | `deploy/single-host` → `/opt/syntropy` |
| Compose project | `syntropy` |
| WG hub | Fresh `10.0.0.1/24` UDP `51820` (new keypair) |
| RADIUS | Tunnel-only `10.0.0.1:1812/1813` |
| SSH | `deploy@173.212.201.114` / `root` for wipe + bootstrap |
| Sole seeded admin | `adejo88@gmail.com` (platform superadmin + owner of **Syntropy Platform**) |
| Sole seeded org | `Syntropy Platform` only |

### Explicit non-goals

- No OpenShip DB dump / restore  
- No secret import  
- No router re-key from the old hub  
- No dual-running the same tenants on both boxes  
- No `docker compose` changes on `169.58.144.247`  
- No demo/test seed beyond `first-admin` (no extra orgs, sites, routers, packages, vouchers)

After `first-admin`, the DB must contain only: that one org, that one user/membership, platform NAS catch-all (`syntropy-cgnat`), and empty business tables. Further orgs/routers/vouchers are created later by the operator in the UI — not by this plan.

---

## Target hostname modes

### Mode A — Launch on `.ng` subdomains (OpenShip apex untouched)

```text
SYNTROPY_BASE_DOMAIN=syntropy.com.ng
SYNTROPY_TENANT_HOSTS=app.syntropy.com.ng
SYNTROPY_ADMIN_HOSTS=platform.syntropy.com.ng
SYNTROPY_PUBLIC_APP_BASE=https://app.syntropy.com.ng
SYNTROPY_PUBLIC_API_BASE=https://app.syntropy.com.ng
SYNTROPY_PUBLIC_PORTAL_BASE=https://app.syntropy.com.ng
SYNTROPY_CORS_ORIGINS=https://app.syntropy.com.ng,https://platform.syntropy.com.ng
SYNTROPY_WG_ENDPOINT_HOST=app.syntropy.com.ng
```

DNS (explicit A records; override any `*.syntropy.com.ng` wildcard):

```text
app.syntropy.com.ng.       A  173.212.201.114   # already set
platform.syntropy.com.ng.  A  173.212.201.114   # required; must not stay on OpenShip wildcard
```

Leave apex / `www` / `admin.syntropy.com.ng` / `api.syntropy.com.ng` on `169.58.144.247` until Mode B.

TLS: HTTP-01 for `app` + `platform` (no DNS API required).

### Mode B — Later public apex on `syntropy.com.ng`

```text
SYNTROPY_BASE_DOMAIN=syntropy.com.ng
SYNTROPY_TENANT_HOSTS=syntropy.com.ng,www.syntropy.com.ng
SYNTROPY_ADMIN_HOSTS=admin.syntropy.com.ng
SYNTROPY_PUBLIC_APP_BASE=https://syntropy.com.ng
SYNTROPY_PUBLIC_API_BASE=https://syntropy.com.ng
SYNTROPY_PUBLIC_PORTAL_BASE=https://syntropy.com.ng
SYNTROPY_CORS_ORIGINS=https://syntropy.com.ng,https://www.syntropy.com.ng,https://admin.syntropy.com.ng
SYNTROPY_WG_ENDPOINT_HOST=syntropy.com.ng
```

DNS (only when operator retires/replaces the old public brand on OpenShip):

```text
syntropy.com.ng.       A  173.212.201.114
www.syntropy.com.ng.   A  173.212.201.114
admin.syntropy.com.ng. A  173.212.201.114
```

**Impact note:** Mode B DNS flip sends *new* public traffic to the empty/new system. It does not move OpenShip tenants. Anyone still using the old OpenShip deployment must be handled as a separate product decision (keep old box, redirect marketing only, etc.). This plan does not migrate them.

---

## Files to create or modify

| File | Responsibility |
| :--- | :--- |
| `deploy/single-host/Caddyfile` | Env-driven tenant/admin host lists (app / apex / www) |
| `deploy/single-host/docker-compose.yml` | Pass host lists + public bases into caddy/api/web |
| `deploy/single-host/generate-env.sh` | Default Mode A host lists from `SYNTROPY_BASE_DOMAIN` |
| `deploy/single-host/cutover-env.sh` | **New.** Switch `.env` Mode A ↔ Mode B |
| `deploy/single-host/wipe-host.sh` | **New.** Destructive Syntropy wipe; keep SSH/Docker/UFW |
| `deploy/single-host/README.md` | Document Mode A / Mode B |
| `docs/ops/2026-12-06-syntropy-com-ng-cutover-runbook.md` | Operator gates + evidence |
| `docs/superpowers/plans/2026-12-06-new-vps-wildcard-to-apex-cutover.md` | This plan |

---

## Phase overview

```text
0  Approvals + DNS for syntropy.com + access
1  Code: host-list support (Caddy/compose/env)
2  Helpers: wipe-host.sh + cutover-env.sh
3  Wipe new VPS → empty
4  Fresh Mode A deploy + seed only adejo88@gmail.com / Syntropy Platform
5  Prove on wildcards (SQL seed shape must still be clean)
6  (Optional later) Mode B apex DNS for syntropy.com.ng
```

---

### Task 0: Gates, access, and DNS for Mode A (`.ng` subdomains)

**Files:**
- Update: `docs/ops/2026-12-06-syntropy-com-ng-cutover-runbook.md`

- [ ] **Step 1: Confirm current DNS**

```bash
dig +short app.syntropy.com.ng A
dig +short platform.syntropy.com.ng A
dig +short syntropy.com.ng A
dig +short admin.syntropy.com.ng A
```

Expected: apex + `admin.syntropy.com.ng` stay on OpenShip (`169.58.144.247`). `app.syntropy.com.ng` should already be `173.212.201.114`.

- [ ] **Step 2: Create Mode A DNS (APPROVAL REQUIRED)**

```text
app.syntropy.com.ng.       A  173.212.201.114   # done
platform.syntropy.com.ng.  A  173.212.201.114   # explicit; override *.syntropy.com.ng wildcard
```

Do **not** move `admin.syntropy.com.ng` or apex yet.

Verify:

```bash
dig +short app.syntropy.com.ng A       # 173.212.201.114
dig +short platform.syntropy.com.ng A  # 173.212.201.114
dig +short syntropy.com.ng A           # still 169.58.144.247
dig +short admin.syntropy.com.ng A     # still 169.58.144.247
```

- [ ] **Step 3: Prove SSH to the new VPS only**

```bash
ssh -o BatchMode=yes deploy@173.212.201.114 'hostname; docker ps --format "{{.Names}}" | head'
ssh -o BatchMode=yes root@173.212.201.114 'ufw status | head'
```

OpenShip SSH is out of scope for this greenfield plan.

- [ ] **Step 4: Commit runbook alignment**

```bash
git add docs/ops/2026-12-06-syntropy-com-ng-cutover-runbook.md docs/superpowers/plans/2026-12-06-new-vps-wildcard-to-apex-cutover.md
git commit -m "docs: greenfield new VPS plan (no OpenShip import)"
```

---

### Task 1: Make single-host hostnames Mode A / Mode B friendly

**Files:**
- Modify: `deploy/single-host/Caddyfile`
- Modify: `deploy/single-host/docker-compose.yml`
- Modify: `deploy/single-host/generate-env.sh`
- Modify: `deploy/single-host/README.md`

- [ ] **Step 1: Env-driven Caddy site blocks**

Replace hardcoded `app.{$SYNTROPY_BASE_DOMAIN}` / `admin.{$SYNTROPY_BASE_DOMAIN}` with:

```caddy
{$SYNTROPY_TENANT_HOSTS} {
	import security_headers
	import syntropy_proxy
}

{$SYNTROPY_ADMIN_HOSTS} {
	import security_headers
	import syntropy_proxy
}
```

Host list values are comma-separated hostnames without schemes (Caddy multi-host site address), e.g. `syntropy.com.ng,www.syntropy.com.ng`.

Keep `(security_headers)` and `(syntropy_proxy)` unchanged.

- [ ] **Step 2: Pass host lists through compose**

On `caddy` service environment, add `SYNTROPY_TENANT_HOSTS` and `SYNTROPY_ADMIN_HOSTS`.

On `api` / `web`, drive public bases and CORS from `/opt/syntropy/.env` (set by `generate-env.sh` / `cutover-env.sh`). Keep `SYNTROPY_ADMIN_HOSTS` on `web` for `src/proxy.ts`. Keep `SYNTROPY_TRUSTED_PROXY_CIDRS` pinned to Caddy’s IP.

- [ ] **Step 3: Default Mode A keys in `generate-env.sh`**

```bash
set_kv SYNTROPY_TENANT_HOSTS "${SYNTROPY_TENANT_HOSTS:-app.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_ADMIN_HOSTS "${SYNTROPY_ADMIN_HOSTS:-admin.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_PUBLIC_APP_BASE "${SYNTROPY_PUBLIC_APP_BASE:-https://app.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_PUBLIC_API_BASE "${SYNTROPY_PUBLIC_API_BASE:-https://app.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_PUBLIC_PORTAL_BASE "${SYNTROPY_PUBLIC_PORTAL_BASE:-https://app.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_CORS_ORIGINS "${SYNTROPY_CORS_ORIGINS:-https://app.$SYNTROPY_BASE_DOMAIN,https://admin.$SYNTROPY_BASE_DOMAIN}"
```

Fresh secrets stay on `put` (generate once; never import from OpenShip).

- [ ] **Step 4: README — Hostname modes**

Document Mode A (`syntropy.com`) and Mode B (`syntropy.com.ng` apex) and state clearly: greenfield; no OpenShip import.

- [ ] **Step 5: Commit**

```bash
git add deploy/single-host/Caddyfile deploy/single-host/docker-compose.yml deploy/single-host/generate-env.sh deploy/single-host/README.md
git commit -m "feat(single-host): env-driven tenant/admin hosts for wildcard and apex modes"
```

---

### Task 2: Add wipe + cutover helpers

**Files:**
- Create: `deploy/single-host/wipe-host.sh`
- Create: `deploy/single-host/cutover-env.sh`

- [ ] **Step 1: `wipe-host.sh`**

Requirements:

1. Require `CONFIRM=WIPE-173.212.201.114` (or matching hostname).
2. `docker compose -p syntropy down` (never touch OpenShip).
3. Remove named volumes `syntropy-pg`, `syntropy-caddy-data`, `syntropy-caddy-config`, `syntropy-hub-agent-data`.
4. With `WIPE_SECRETS=1`, delete `/opt/syntropy/.env`, `/opt/syntropy/wireguard`, releases, backups, `current`.
5. Preserve `deploy` user, Docker engine, UFW, SSH, fail2ban.
6. Print a short “empty host” verification checklist at the end.

- [ ] **Step 2: `cutover-env.sh`**

```bash
#!/usr/bin/env bash
# Usage: cutover-env.sh mode-a|mode-b
set -euo pipefail
ROOT=/opt/syntropy
ENV_FILE=$ROOT/.env
mode=${1:?mode-a|mode-b}
# set_kv helper writes key=value into ENV_FILE

case "$mode" in
  mode-a)
    set_kv SYNTROPY_BASE_DOMAIN syntropy.com
    set_kv SYNTROPY_TENANT_HOSTS app.syntropy.com
    set_kv SYNTROPY_ADMIN_HOSTS admin.syntropy.com
    set_kv SYNTROPY_PUBLIC_APP_BASE https://app.syntropy.com
    set_kv SYNTROPY_PUBLIC_API_BASE https://app.syntropy.com
    set_kv SYNTROPY_PUBLIC_PORTAL_BASE https://app.syntropy.com
    set_kv SYNTROPY_CORS_ORIGINS https://app.syntropy.com,https://admin.syntropy.com
    set_kv SYNTROPY_WG_ENDPOINT_HOST app.syntropy.com
    ;;
  mode-b)
    set_kv SYNTROPY_BASE_DOMAIN syntropy.com.ng
    set_kv SYNTROPY_TENANT_HOSTS syntropy.com.ng,www.syntropy.com.ng
    set_kv SYNTROPY_ADMIN_HOSTS admin.syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_APP_BASE https://syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_API_BASE https://syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_PORTAL_BASE https://syntropy.com.ng
    set_kv SYNTROPY_CORS_ORIGINS https://syntropy.com.ng,https://www.syntropy.com.ng,https://admin.syntropy.com.ng
    set_kv SYNTROPY_WG_ENDPOINT_HOST syntropy.com.ng
    ;;
esac
```

Does **not** rotate secrets or touch Postgres data.

- [ ] **Step 3: Commit**

```bash
git add deploy/single-host/wipe-host.sh deploy/single-host/cutover-env.sh
git commit -m "feat(single-host): wipe and hostname cutover helpers for greenfield VPS"
```

---

### Task 3: Wipe the new VPS clean (APPROVAL REQUIRED)

- [ ] **Step 1: Optional off-box copy of current staging dump (discardable)**

Only if you care about forensic keep of the *old staging* content on this box. Not production.

```bash
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-backup' || true
```

- [ ] **Step 2: Run wipe**

```bash
ssh root@173.212.201.114 'CONFIRM=WIPE-173.212.201.114 WIPE_SECRETS=1 bash -s' < deploy/single-host/wipe-host.sh
```

- [ ] **Step 3: Verify empty**

```bash
ssh root@173.212.201.114 'docker ps -a | grep syntropy || echo NONE; ls /opt/syntropy 2>/dev/null || echo NO_OPT'
```

Expected: no syntropy containers; no `.env` / wireguard / postgres volume.

- [ ] **Step 4: Re-bootstrap only if needed**

If Docker/`deploy`/UFW already healthy, skip. Otherwise:

```bash
ssh root@173.212.201.114 'bash -s' < deploy/single-host/bootstrap-host.sh
ssh root@173.212.201.114 'bash -s' < deploy/single-host/harden-ssh.sh   # only after key auth proven
```

---

### Task 4: Fresh Mode A production deploy

- [ ] **Step 1: Deploy from laptop**

On a commit that includes Tasks 1–2:

```bash
SYNTROPY_BASE_DOMAIN=syntropy.com.ng \
SYNTROPY_PUBLIC_IP=173.212.201.114 \
make deploy-single-host HOST=deploy@173.212.201.114 ARGS=--install-units
```

`generate-env.sh` creates **new** secrets and a **new** WG hub keypair. Immediately run `cutover-env.sh mode-a` so admin host is `platform.syntropy.com.ng` (not live `admin.`).

- [ ] **Step 2: Pin Mode A host lists**

```bash
ssh deploy@173.212.201.114 'bash /opt/syntropy/current/deploy/single-host/cutover-env.sh mode-a'
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-compose up -d'
```

- [ ] **Step 3: Health evidence**

```bash
curl -fsS https://app.syntropy.com.ng/healthz
curl -fsS https://app.syntropy.com.ng/readyz
curl -fsS -o /dev/null -w "%{http_code}\n" https://platform.syntropy.com.ng/
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-compose ps'
```

Expected: 200s; all services healthy; LE certs for app/admin.

- [ ] **Step 4: Seed ONLY org admin `adejo88@gmail.com` on Syntropy Platform**

Use `first-admin` exactly once. It creates the operator workspace + owner via `provision-admin` (no router, no demo packages/vouchers), then promotes the account to platform superadmin.

```bash
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-first-admin adejo88@gmail.com "Syntropy Platform"'
# credentials → /opt/syntropy/.admin-creds (mode 600); do not print the password into chat/logs
```

Do **not**:

- run a second `first-admin` / `provision-admin` for another email or org  
- seed lab `SYNTROPY_SEED_ADMIN_*`  
- create sites, routers, packages, voucher batches, activation codes, or company registrations as part of this plan  
- leave leftover test orgs from the pre-wipe staging box (wipe in Task 3 must have removed them)

- [ ] **Step 5: Verify seed shape (SQL evidence)**

```bash
ssh deploy@173.212.201.114 'docker exec syntropy-postgres-1 psql -U postgres -d syntropy -c "
SELECT name, status FROM organizations;
SELECT email, is_platform_admin, platform_role, status FROM users;
SELECT u.email, o.name, om.role FROM org_members om
  JOIN users u ON u.id=om.user_id JOIN organizations o ON o.id=om.org_id;
SELECT shortname, nasname FROM nas;
SELECT
  (SELECT count(*) FROM sites) AS sites,
  (SELECT count(*) FROM routers) AS routers,
  (SELECT count(*) FROM packages) AS packages,
  (SELECT count(*) FROM vouchers) AS vouchers,
  (SELECT count(*) FROM voucher_batches) AS voucher_batches,
  (SELECT count(*) FROM entitlements) AS entitlements,
  (SELECT count(*) FROM activation_codes) AS activation_codes;
"'
```

Expected:

| Check | Value |
| :--- | :--- |
| organizations | exactly 1 row: `Syntropy Platform` / `active` |
| users | exactly 1 row: `adejo88@gmail.com`, `is_platform_admin=t`, `platform_role=superadmin` |
| org_members | exactly 1 row: that user, role `owner` |
| nas | `syntropy-cgnat` present (platform catch-all); no router NAS yet |
| sites / routers / packages / vouchers / batches / entitlements / activation_codes | all `0` |

- [ ] **Step 6: Operator smoke (login only; no demo data)**

- Sign in at `https://app.syntropy.com.ng` as `adejo88@gmail.com` (password from `/opt/syntropy/.admin-creds`)  
- Open `https://platform.syntropy.com.ng/platform`  
- Change password in-account when convenient  
- Stop. Do not enroll routers or mint vouchers in this task unless the operator later asks outside this plan.

---

### Task 5: Prove Mode A (go-live on wildcards)

- [ ] **Step 1: Automated checks**

```bash
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-backup'
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-restore-test'
ssh deploy@173.212.201.114 'docker exec syntropy-wireguard-1 wg show | head'
```

- [ ] **Step 2: Go/no-go for declaring Mode A production**

| Check | Yes/No |
| :--- | :--- |
| `app.syntropy.com.ng` / `platform.syntropy.com.ng` healthy + valid TLS | |
| Fresh secrets generated on this host only | |
| Sole admin `adejo88@gmail.com` / sole org `Syntropy Platform`; SQL seed shape matches Task 4 Step 5 | |
| No leftover test orgs, routers, packages, or vouchers | |
| Backup timer installed; backup + restore-test OK | |
| Contabo + UFW allow 22/80/443/tcp, 443/udp, 51820/udp | |
| `syntropy.com.ng` still on OpenShip (unchanged) | |

Mode A is the new production URL until Mode B is explicitly approved.

---

### Task 6: Optional later — Mode B apex on `syntropy.com.ng`

**APPROVAL REQUIRED.** This only changes public DNS brand to the **same greenfield DB**. It does not bring OpenShip tenants along.

- [ ] **Step 1: Lower TTL on `syntropy.com.ng` records in advance**

- [ ] **Step 2: Switch env on new VPS**

```bash
ssh deploy@173.212.201.114 'bash /opt/syntropy/current/deploy/single-host/cutover-env.sh mode-b'
ssh deploy@173.212.201.114 '/opt/syntropy/bin/syntropy-compose up -d'
```

- [ ] **Step 3: Pre-flight with `--resolve` if certs allow; else flip DNS then verify**

```bash
curl -fsS --resolve syntropy.com.ng:443:173.212.201.114 https://syntropy.com.ng/healthz || true
```

- [ ] **Step 4: Point apex DNS at `173.212.201.114`**

```text
syntropy.com.ng / www / admin → 173.212.201.114
```

- [ ] **Step 5: Verify**

```bash
dig +short syntropy.com.ng A
curl -fsS https://syntropy.com.ng/healthz
curl -fsS -o /dev/null -w "%{http_code}\n" https://admin.syntropy.com.ng/platform
```

- [ ] **Step 6: Rollback (DNS only)**

If Mode B fails: point `syntropy.com.ng` records back to `169.58.144.247` **or** back to prior values. New VPS keeps running on `app.syntropy.com` (Mode A still valid if you re-run `cutover-env.sh mode-a`).

---

## Risk register

| Risk | Impact | Mitigation |
| :--- | :--- | :--- |
| Accidental OpenShip import | Contaminates greenfield | Forbidden by prompt + plan; no import scripts |
| Wiping without confirm | Lose staging on new box | `CONFIRM=WIPE-…` gate |
| Flipping apex too early | Public brand hits empty/new system while operators unready | Mode A go-live first; Mode B optional + approval |
| Assuming old routers work on new hub | They will not (new WG key) | Re-enroll routers on the new system |
| Wildcard TLS without DNS-01 | Cert errors | Cert `app` + `admin` via HTTP-01 |
| Touching OpenShip compose | Collateral on Jengre/AURIX | Out of scope; never SSH-change that host for this plan |

---

## Success criteria

1. `173.212.201.114` wiped clean, then fresh single-host deploy with **new** secrets.  
2. No OpenShip data or secrets on the new box.  
3. Seeded data is **only** `adejo88@gmail.com` (platform superadmin + org owner) on **Syntropy Platform**; no demo fleet/commerce rows.  
4. Production reachable at `https://app.syntropy.com.ng` and `https://platform.syntropy.com.ng`.  
5. Mode B is a documented env + DNS switch when the operator wants apex `syntropy.com.ng` on this greenfield system.  
6. OpenShip / Jengre / AURIX left alone.

---

## Self-review

1. **Spec coverage:** Clean wipe ✓, empty/new system ✓, wildcards on `syntropy.com` ✓, easier apex later ✓, **no import** ✓, sole seed `adejo88@gmail.com` / `Syntropy Platform` ✓.  
2. **Placeholders:** None required for OpenShip discovery — OpenShip is out of scope.  
3. **Consistency:** Mode A/B keys match across Caddy, compose, generate-env, cutover-env; first-admin email is `adejo88@gmail.com` everywhere.

---

## Execution handoff

Plan updated at `docs/superpowers/plans/2026-12-06-new-vps-wildcard-to-apex-cutover.md`.

**Two execution options:**

1. **Subagent-Driven (recommended)** — fresh subagent per task  
2. **Inline Execution** — run in this session with checkpoints  

Which approach do you want?
