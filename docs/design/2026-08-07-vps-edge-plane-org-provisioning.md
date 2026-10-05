# Syntropy Single-VPS Platform — Org Provisioning, Control Center & Router Onboarding

| Field | Value |
| :--- | :--- |
| **Status** | Active draft — implementation authority (MVP scope locked) |
| **Date** | 2026-08-07 (updated: two-stage core/edge + host WG + inventory) |
| **Type** | Breaking architecture + product flow redesign |
| **Related** | ADR 0007, ADR 0008, ADR 0013 (signup posture), router-setup system, bootstrap v6, HixNet feature map |
| **Drivers** | Railway lacks UDP; WG + RADIUS require a real host; product must go live like [HixNet](https://hixwifi.com/) |
| **MVP scope** | **Platform deploy (script):** core + edge Docker; **host WG pre-installed**. **Org create = DB + inventory only** (no Docker from API). **No seed org.** |
| **Amendment 2026-10-03** | [ADR 0013](../adr/0013-tenant-provisioning-posture.md): on a public host `POST /v1/onboarding/organizations` is **unmounted by default** (`SYNTROPY_ALLOW_SIGNUP=0`), so the first owner is minted with `docker compose --profile tools run --rm provision-admin`. Every "Get started creates the org" step below still describes the flow, but only applies when signup is deliberately opened. Stage 1/Stage 2 architecture, the no-seed rules, and the customer-facing portal are unchanged. |

---

## 0. Architectural clarification (authoritative)

This section locks three requirements so implementation cannot drift.

### 0.1 Two stages: Core platform vs Edge (per organization)

```
┌─────────────────────────────────────────────────────────────────────────┐
│ STAGE 1 — CORE PLATFORM (always on the Contabo VPS)                     │
│ Deployed once with Docker Compose (default / “core” services)           │
│                                                                         │
│   caddy/nginx  →  web (Next.js)  →  api + worker (Go)  →  postgres       │
│                   provisioner (runs as part of API/worker process)      │
│                                                                         │
│ Purpose: homepage, Get started, login, dashboard, money, packages,      │
│          orchestrate edge, store inventory, generate router scripts     │
└───────────────────────────────┬─────────────────────────────────────────┘
                                │ owner creates organization
                                │ provisioner runs Stage 2
                                ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ STAGE 2 — EDGE PLANE (for that organization)                            │
│ Provisioned when the org is created (progress UI)                       │
│                                                                         │
│   Docker (org-scoped or shared-with-org-identity):                      │
│     • FreeRADIUS (UDP 1812/1813)                                        │
│     • hub-agent (peers, CoA, status for dashboard)                      │
│                                                                         │
│   Host-native (not “just another app container” for the datapath):      │
│     • WireGuard kernel interface on the VPS                             │
│                                                                         │
│   Then: write inventory into Postgres (org_network_profiles, …)         │
└───────────────────────────────┬─────────────────────────────────────────┘
                                │ later: router wizard reads inventory
                                ▼
                         MikroTik .rsc / zero-touch
```

| Stage | What | When | Docker? |
| :--- | :--- | :--- | :--- |
| **0 — Host WG** | Kernel WireGuard interface | **Before or with VPS deploy** (already installed on Contabo) | **No** — native |
| **1 — Core** | Web, API, worker, database | **`deploy/vps/deploy.sh`** (ops) | **Yes** |
| **2 — Edge (platform)** | FreeRADIUS, hub-agent | **Same deploy script** (shared edge, all orgs) | **Yes** |
| **3 — Org create** | User, org, RADIUS secret, **inventory row** from env | **Get started** (app) | **No Docker** — DB only |
| **4 — Router** | Peer IP, hub-agent upsert, `nas`, `.rsc` | **Admin Setup wizard** | Uses pre-deployed edge |

**Why split stages (senior architect rationale)**

1. **Separation of control plane vs network plane** — Control plane (HTTP SaaS) should start without depending on UDP daemons. Network plane is security- and ops-sensitive.  
2. **Fast, safe signup** — Org create is **DB + inventory only** (&lt; seconds). Platform edge is pre-deployed by **`deploy/vps/deploy.sh`**, never by the API.  
3. **Reproducibility** — Core and edge images/Compose files are versioned in git; VPS deploy script is the single ops entrypoint.  
4. **Privilege boundary** — API has **no docker.sock**. Ops alone starts containers.  
5. **Per-org data** — Secrets, NAS rows, peer IPAM, and inventory rows are **scoped to the org**; shared FreeRADIUS/WG serve all orgs on one VPS (MVP).

**MVP vs scale**

| Concern | MVP (one Contabo VPS, first org) | Later |
| :--- | :--- | :--- |
| FreeRADIUS | One Docker service; org secrets/NAS rows in SQL | Per-org RADIUS container if isolation required |
| hub-agent | One Docker service; peers tagged by `org_id`/`router_id` | Per-org agent or multi-tenant agent |
| WireGuard | **One host interface** (e.g. `wg-syntropy`), peers allocated per router under that org | Per-org listen port / netns / multi-hub |

“Per organization” always means **logical isolation in DB + config**. Physical isolation (extra containers/ports) is a scaling step, not a contradiction.

### 0.2 Provisioned information is stored for router provisioning

When Stage 2 finishes successfully, the system **persists an inventory** so the router wizard never depends on “whatever is in random env on the day you deploy.”

| Stored (Postgres) | Used for |
| :--- | :--- |
| `organizations` + owner membership | Login, tenancy |
| Org **RADIUS secret** (KMS envelope) | MikroTik `/radius` secret; FreeRADIUS `nas` rows |
| `org_network_profiles.wg_endpoint_host` + `wg_endpoint_port` | `.rsc` WireGuard peer `endpoint-address` / `endpoint-port` |
| `org_network_profiles.wg_hub_public_key` | `.rsc` peer `public-key` (hub’s public key) |
| `org_network_profiles.wg_subnet` + `wg_next_peer_octet` | Allocate each router’s tunnel IP (`10.66.0.x/32`) |
| `org_network_profiles.radius_host` + auth/acct ports | `.rsc` RADIUS `address=` and ports |
| `hub_agent_base_url` (internal) | API → peer upsert / CoA / online status |
| Job steps + logs | Progress UI + support |

```
Ops: deploy/vps/deploy.sh → Docker core+edge + verify host WG
Owner creates org
    → WRITE inventory to DB (from platform env; no Docker)
    → Owner opens Router Setup
    → READ inventory from DB
    → hub-agent peer + Generate zero-touch /.rsc
    → MikroTik connects to stored WG endpoint + RADIUS host
```

If inventory is missing or `status != ready`, **router bootstrap is blocked** with a clear message.

### 0.3 WireGuard is installed natively on the VPS

**Decision: WireGuard hub datapath = host/kernel on Contabo Ubuntu.**

| Layer | How | Why |
| :--- | :--- | :--- |
| **Kernel module** | Ubuntu 22.04/24.04 includes WG in modern kernels; ensure `wireguard` tools installed (`wireguard-tools`) | Industry default for production hubs; performance and stability |
| **Interface** | Host interface e.g. `wg-syntropy`, `ListenPort=51820`, address `10.66.0.1/24` | MikroTik peers need a real UDP listener on the public IP |
| **Keys** | Private key **only on host** (file or secret); public key in DB inventory | Private key never sent to browser or MikroTik script as hub key |
| **Peer management** | hub-agent (Docker) calls `wg set` / netlink on the **host** interface (needs privileges: host network or mounted wireguard control) | Control plane stays in Docker; datapath stays kernel |
| **Dashboard** | Syntropy Admin shows online/offline from handshake data (hub-agent + DB), not a separate “WireGuard product” requirement | Operator UX |

**What this means on Contabo**

1. Order **Ubuntu LTS** + public IPv4 (no special “WireGuard SKU” required).  
2. Install **Docker Engine + Compose** for Stage 1 and Stage 2 containers.  
3. Install **WireGuard on the host** (`apt install wireguard wireguard-tools` or kernel already present).  
4. Create hub interface + keys **once** (host init); Stage 2 org provision **registers** that hub’s public endpoint into the org inventory and ensures FreeRADIUS/hub-agent Docker services.  
5. Open firewall: TCP 80/443, UDP **51820**, UDP **1812/1813**.

**Why not “only Docker WireGuard” for the hub?**

- Containers that do WireGuard still need the **host kernel module** and usually `NET_ADMIN`, `SYS_MODULE`, and/or `network_mode: host`.  
- You do not avoid kernel WG; you only move config into a container.  
- For a **fleet hub** (many MikroTik reverse tunnels), **host-native `wg` + privileged hub-agent** is the clearer ops model: one listen port, one interface, peers added per router.

Docker **is still used** for FreeRADIUS, hub-agent, web, api, postgres. WireGuard is the exception that is **host-native by design**.

### 0.4 Contabo mental model (one box)

```
Contabo Ubuntu VPS
├── [HOST] WireGuard interface wg-syntropy :51820/udp     ← native
├── [DOCKER core]  web, api, worker, postgres             ← Stage 1
└── [DOCKER edge]  freeradius, hub-agent                  ← Stage 2 (per org lifecycle)
         │
         └── hub-agent configures HOST WireGuard peers
         └── FreeRADIUS uses HOST/Docker network → Postgres
```

---

## 1. Executive summary (MVP locked)

### 1.1 What we are building first

1. **One Contabo VPS** (Ubuntu + public IPv4): host WireGuard + Docker.  
2. **Stage 1 — Core (Docker):** web, api, worker, postgres, provisioner. Deployed before any organization exists.  
3. **Stage 2 — Edge (per org):** Docker FreeRADIUS + hub-agent; host WireGuard already present; **inventory written to DB**.  
4. **No seed organization** — first real owner comes from `provision-admin` on a public host, or **Get started** when `SYNTROPY_ALLOW_SIGNUP=1` (ADR 0013).  
5. **User journey** mirrors HixNet:

| Step | What the user sees |
| :--- | :--- |
| 1 | Marketing homepage |
| 2 | **Get started** → create organization **or** login *(create only when signup open — ADR 0013)* |
| 3 | Submit → **wait UI** while Stage 2 edge is provisioned for **this org** |
| 4 | Endpoints/keys stored in **database** |
| 5 | Auto **login** → **org dashboard** |
| 6 | **Router wizard** (reads DB inventory) |
| 7 | Router **online** → **plans / vouchers** |

### 1.2 Decision summary

| Decision | Choice |
| :--- | :--- |
| Hosting | Single Contabo VPS (MVP) |
| Stage 1 | Docker: web, api, worker, postgres |
| Stage 2 | Docker: FreeRADIUS, hub-agent; **host-native WireGuard** |
| Org create | Triggers Stage 2 provision + **inventory persistence** |
| Seed org | **None** |
| Router scripts | Built only from **DB inventory** |
| WireGuard | **Native on VPS** (kernel + `wg` tools) |

---

## 2. Product north star — HixNet (`https://hixwifi.com/`)

HixNet is the UX and capability floor. Full inventory remains in §16. For MVP we implement the **critical path** only:

```
Homepage → Get started / Login → Create org (provision) → Dashboard
  → Add router (wizard) → Online → Plans & vouchers → Revenue
```

### 2.1 Homepage (marketing)

Inspired by HixNet:

- Hero: turn WiFi into revenue  
- Pillars: payments, fleet, white-label portal, zero-touch  
- Stack badges: MikroTik · FreeRADIUS · Mobile Money · WireGuard  
- Primary CTA: **Request access** (→ `/get-started`; form or panel depends on signup state — ADR 0013)  
- Secondary: **Sign in** / Chat  

### 2.2 Auth vs org create

| User state | “Get started” behavior |
| :--- | :--- |
| No session | Show **Create organization** form (owner account + org in one flow) when `signup-state` reports open; otherwise a "workspaces are set up with us" panel + **Sign in** (ADR 0013) |
| Session, no org | Show **Create organization** (attach as owner) — same signup-state gate |
| Session + org membership | Redirect to **org dashboard** (or org switcher later) |
| “Sign in” / account found | Show **Login** page |

“If not found present create; if found present login” is implemented as:

- **Get started** = primary onboarding path (create org + first owner) **when signup is open**; closed by default on a public host, where `provision-admin` mints the first owner (ADR 0013).  
- **Sign in** = existing users.  
- Login failure / unknown email offers link to **Get started**.

---

## 3. End-to-end user journey (canonical)

```
┌──────────────┐   Get started    ┌─────────────────────┐
│  Homepage    │ ───────────────► │ Create org form     │
│  (public)    │                  │ name, email, phone, │
│              │   Sign in        │ password, business  │
│              │ ───────────────► │ Login form          │
└──────────────┘                  └──────────┬──────────┘
                                             │ Submit
                                             ▼
                                  ┌─────────────────────┐
                                  │ Provisioning screen │
                                  │ progress checklist  │
                                  │ (poll job status)   │
                                  └──────────┬──────────┘
                                             │ status=ready
                                             ▼
                                  ┌─────────────────────┐
                                  │ Org Dashboard       │
                                  │ (Control Center)    │
                                  └──────────┬──────────┘
                                             │
                    ┌────────────────────────┼────────────────────────┐
                    ▼                        ▼                        ▼
             Router Setup             Plans / Packages          Settings
             wizard                   & Vouchers                payments
                    │                        ▲
                    │ router online          │
                    └────────────────────────┘
```

### 3.1 Step detail

#### A. Homepage

- Public marketing site (Next.js).  
- CTAs: **Request access** (label; href `/get-started`), **Sign in** (ADR 0013).

#### B. Create organization form

Minimum fields (MVP):

| Field | Required | Notes |
| :--- | :---: | :--- |
| Owner full name | Yes | |
| Email | Yes | Login identity |
| Phone | Yes | Comms / support |
| Password | Yes | |
| Organization / business name | Yes | Display name |
| Country / currency | Yes | Default NG / NGN or UG / UGX |
| Optional: location | No | |

On submit:

1. Validate uniqueness (email).  
2. Create `users` + `organizations` + owner membership.  
3. Create `provision_jobs` row `status=queued`.  
4. Return `job_id` + temporary session or one-time progress token.  
5. Redirect to **`/onboarding/provisioning?job=…`**.

#### C. Provisioning wait UI (critical)

User **must not** land in an empty dashboard before the **network stack is installed and the org profile is ready**.

UI shows a live checklist (poll every 1–2s or SSE). Each step maps to a **real host action** (§7):

| # | Step label (UI) | What actually runs |
| :---: | :--- | :--- |
| 1 | Creating your organization | Insert `organizations` + owner user + membership (**no seed org**) |
| 2 | Preparing database for AAA | Ensure FreeRADIUS SQL schema / grants |
| 3 | Generating RADIUS credentials | Generate org RADIUS secret; KMS-encrypt; store on org |
| 4 | Installing / configuring FreeRADIUS | Packages or containers, `radiusd.conf`, SQL module, clients, restart, health |
| 5 | Installing / configuring WireGuard | Kernel interface, hub keys, listen UDP 51820, sysctl, firewall |
| 6 | Starting hub agent | Peer store + CoA path + status API for dashboard |
| 7 | Wiring control plane to edge | Write `org_network_profiles` endpoints/keys used by router wizard |
| 8 | Verifying services | UDP ports open, FR responds, WG `wg show`, hub-agent `/healthz` |
| 9 | Ready | `status=ready` → issue session → control center |

Progress API: `GET /v1/onboarding/jobs/{jobId}` → `{ status, steps[], percent, error }`.

On **ready**:

- Issue **access + refresh tokens**.  
- Redirect to **`/admin`** (org dashboard / control center).

On **failed**:

- Show error + **Retry provision** (idempotent — re-run install/configure safely).  
- Support contact path.

**No seed organization, no starter packages, no fake routers** are created during this flow.

#### D. Organization dashboard (control center)

Primary nav (MVP):

| Area | Purpose |
| :--- | :--- |
| **Overview** | Online routers, today revenue, open setup CTA |
| **Sites & Routers** | List + **Setup** wizard |
| **Plans** | Packages (hotspot/PPPoE) |
| **Vouchers** | Batches, print, agent wholesale later |
| **Sessions** | Live users, kick |
| **Payments** | Gateway keys / verify |
| **Settings** | Branding, team (later), org profile |

Empty-state CTA after first login:

1. **Add your first router**  
2. (After online) **Create your first plan / vouchers**

#### E. Router onboarding (wizard)

Uses the **router setup system** design + bootstrap v6, but endpoints come from **DB provision records**, not Railway env hacks:

1. **Details** — name, portal slug, hotspot DNS, WAN  
2. **Provisioning** — generate `.rsc` / zero-touch using **org’s WG endpoint + hub public key + RADIUS host/secret** from DB  
3. **Wait Online** — handshake on VPS WG hub  
4. **Hotspot & PPPoE** — ports, apply (when online)  

#### F. Vouchers / plans

Only after at least one router is **online** (soft gate with override):

- Create package (price, duration, rate, sessions)  
- Generate voucher batch  
- Print / agent sale (phase 2 polish)

---

## 4. Single-VPS architecture (everything on one machine)

### 4.1 Topology

```
                    Public Internet
                           │
              ┌────────────┴────────────┐
              │   Single VPS            │
              │   Public IPv4           │
              │                         │
              │  :443  Caddy/Nginx TLS  │
              │    ├─ web (Next.js)     │  ← homepage, get started, admin, gate
              │    └─ api (Go)          │  ← REST, webhooks, bootstrap tokens
              │                         │
              │  :5432 Postgres (local) │  ← app + RADIUS SQL
              │                         │
              │  :1812/1813 UDP FreeRADIUS
              │  :51820 UDP WireGuard hub
              │  :8090 hub-agent (localhost only)
              │  worker (same binary/process or systemd)
              │                         │
              └────────────┬────────────┘
                           │
              MikroTik fleet (CGNAT OK)
                 WG client → :51820
                 RADIUS → :1812/:1813
```

### 4.2 Process layout (MVP)

| Unit | How it runs | Notes |
| :--- | :--- | :--- |
| **Caddy** | systemd | TLS (Let’s Encrypt), reverse proxy to web:3000 + api:8080 |
| **apps/web** | Node/Next or static+SSR | Homepage + onboarding + admin + portal |
| **services/api** | systemd | Migrations on start, JWT, provision jobs |
| **services/worker** | systemd | Outbox provision RADIUS users, CoA via hub-agent |
| **Postgres 16** | apt/docker | Single DB; app schema + FreeRADIUS tables |
| **FreeRADIUS** | docker or package | SQL against same Postgres |
| **WireGuard with WGDashboard** | kernel `wg0` | Hub interface; peers managed by hub-agent |
| **hub-agent** | systemd localhost | Peers + CoA + ROS apply proxy |

Docker Compose **optional** for FR/WG/hub-agent; web+api may be bare metal or compose. Prefer **one compose file** for the whole stack on the VPS for reproducibility.

### 4.3 Ports exposed publicly

| Port | Proto | Service |
| :--- | :--- | :--- |
| 443 | TCP | HTTPS (web + API) |
| 80 | TCP | ACME redirect |
| 51820 | UDP | WireGuard hub |
| 1812 | UDP | RADIUS auth |
| 1813 | UDP | RADIUS acct |
| 22 | TCP | SSH (key-only, restricted) |

**Not public:** Postgres, hub-agent, RouterOS API, metrics admin.

### 4.4 Why single VPS for MVP

| Benefit | |
| :--- | :--- |
| UDP works | WG + RADIUS on real host |
| Simple ops | One box, one compose, one backup |
| Low latency between API and FR/WG | Localhost / docker network |
| Matches “provision org then onboard routers” | All state local and in one DB |
| Cost | One VPS until multi-tenant scale forces split |

**Later (out of MVP):** split web/API to Railway/CDN; keep only WG+RADIUS on VPS; multi-org containers; multi-region.

---

## 5. Single-organization first — no seed organization

### 5.1 Rules for MVP

| Rule | Detail |
| :--- | :--- |
| **No seed organization** | Migrations and deploy must **not** insert a lab/demo org, owner, site, router, or package. Empty tenant tables until the first provisioned tenant (`provision-admin`, or **Get started** when signup is open). |
| **No seed admin org** | Remove/disable `SYNTROPY_SEED_ADMIN_*` path for production VPS (lab-only optional flag off by default). |
| First successful signup | Creates the **only** production org for that deployment path we optimize first |
| No multi-VPS scheduler | One host |
| Schema multi-tenant-ready | `org_id` on rows for future orgs |
| Product copy | “Your organization” |

### 5.2 What “provision organization” means

**Provisioning is installing and configuring real services on the VPS**, then **recording the resulting inventory in the database** so the router wizard can generate correct `.rsc` scripts.

It is **not**:

- Only writing placeholder env vars  
- Seeding a demo organization  
- Assuming FreeRADIUS/WG were “already fine” without verification  

It **is**:

| Layer | Action |
| :--- | :--- |
| **Host network** | Ensure UDP 51820, 1812, 1813 allowed; `ip_forward` as needed for hub |
| **FreeRADIUS** | Install (package or container), configure SQL backend, clients, dictionaries, start/enable, verify Auth port |
| **WireGuard** | Install tools, create hub interface, generate/load keys, set listen port, bring up, manage peers via hub-agent |
| **WireGuard + dashboard** | hub-agent exposes peer list / last handshake; control center **Routers** and **Network** views read that status |
| **hub-agent** | Install/start; load hub private key; serve peer upsert + CoA + health |
| **Postgres AAA** | FreeRADIUS tables present; app role grants; org RADIUS secret ready for `nas` rows at router bootstrap |
| **Org identity** | Real owner + org rows only (created by the form) |
| **Inventory DB** | `org_network_profiles` holds public endpoints/keys the wizard uses |

---

## 6. Database model for provisioned resources

```sql
-- Conceptual; implement in migrations
-- IMPORTANT: no seed INSERT of organizations/users/sites/routers/packages

CREATE TABLE org_network_profiles (
  org_id                UUID PRIMARY KEY REFERENCES organizations(id),
  status                TEXT NOT NULL,  -- pending|provisioning|ready|failed
  -- WireGuard (result of install/configure)
  wg_interface_name     TEXT NOT NULL DEFAULT 'wg-syntropy',
  wg_endpoint_host      TEXT NOT NULL,  -- public IP or DNS of this VPS
  wg_endpoint_port      INT  NOT NULL DEFAULT 51820,
  wg_hub_public_key     TEXT NOT NULL,
  -- private key path on host only (never returned to browser)
  wg_hub_private_key_ref TEXT NOT NULL, -- e.g. file:///etc/syntropy/wg/hub.key
  wg_subnet             CIDR NOT NULL,  -- e.g. 10.66.0.0/24
  wg_next_peer_octet    INT  NOT NULL DEFAULT 2,
  -- FreeRADIUS (result of install/configure)
  radius_host           TEXT NOT NULL,
  radius_auth_port      INT  NOT NULL DEFAULT 1812,
  radius_acct_port      INT  NOT NULL DEFAULT 1813,
  radius_service_unit   TEXT,           -- systemd unit or container name
  freeradius_version    TEXT,
  -- hub-agent
  hub_agent_base_url    TEXT NOT NULL DEFAULT 'http://127.0.0.1:8090',
  hub_agent_healthy_at  TIMESTAMPTZ,
  -- install audit
  install_log_ref       TEXT,           -- path or object id of provision log
  provisioned_at        TIMESTAMPTZ,
  last_error            TEXT,
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE org_provision_jobs (
  id            UUID PRIMARY KEY,
  org_id        UUID NOT NULL REFERENCES organizations(id),
  status        TEXT NOT NULL,  -- queued|running|ready|failed
  steps         JSONB NOT NULL DEFAULT '[]',
  -- each step: { "id", "label", "status": "pending|running|ok|failed", "detail", "started_at", "finished_at" }
  percent       INT NOT NULL DEFAULT 0,
  error_message TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finished_at   TIMESTAMPTZ
);

-- Optional: record each installed host capability for support/debug
CREATE TABLE host_service_inventory (
  id            UUID PRIMARY KEY,
  service_name  TEXT NOT NULL,  -- freeradius|wireguard|hub-agent|postgres|caddy
  version       TEXT,
  listen        TEXT,           -- e.g. 0.0.0.0:1812/udp
  unit_or_container TEXT,
  healthy       BOOLEAN NOT NULL DEFAULT false,
  checked_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  metadata      JSONB
);
```

### 6.1 Router bootstrap reads only DB (after real install)

```
Bootstrap(router)
  → load org_network_profiles WHERE status=ready
  → allocate router WG IP from wg_subnet + wg_next_peer_octet
  → upsert FreeRADIUS nas row for this router (shortname = nas_identifier)
  → upsert hub-agent peer desired state
  → RenderRSC(
        WGEndpoint, WGHubPublicKey, RadiusHost, ports, RadiusSecret
     )
```

---

## 7. How resources are provisioned when the owner creates an organization

This is the **authoritative sequence**. Trigger: `POST /v1/onboarding/organizations` after form submit.

### 7.0 Preconditions (VPS base image)

Before any owner arrives, the VPS only has **platform scaffolding** (not a tenant):

| Present | Not present |
| :--- | :--- |
| OS, Docker/Compose or packages, Caddy | No `organizations` rows |
| Syntropy API + web + worker binaries | No seed admin org |
| Postgres running, **migrations applied** (empty tenants) | No routers, packages, vouchers |
| Provisioner binary/service with root or rootless docker socket for installs | |

Optional **platform bootstrap** (`syntropy-host-prepare`) may pre-install packages once for speed; **org provision still configures and verifies** them for the new org and never assumes a tenant exists.

### 7.1 Job lifecycle

```
queued → running → ready | failed
```

All steps are **idempotent**: retry re-runs configure safely (re-write configs, restart units, skip if already correct).

### 7.2 Step-by-step provision (install + configure + record)

#### Step 1 — Create organization & owner (data only)

| Action | Detail |
| :--- | :--- |
| Insert | `users` (owner email/password hash), `organizations` (name, currency), membership `role=owner` |
| Create | `org_provision_jobs` with all steps `pending` |
| Create | `org_network_profiles` with `status=provisioning` |
| Explicitly **do not** | Insert seed site, seed router, seed package, seed voucher, seed agent |

#### Step 2 — Database readiness for AAA

| Action | Detail |
| :--- | :--- |
| Ensure | FreeRADIUS SQL tables exist (`nas`, `radcheck`, `radreply`, `radacct`, …) — via migrations or `freeradius` schema script |
| Ensure | App DB role can write `nas` / entitlement provision tables |
| Ensure | Worker can claim outbox events |
| Verify | `SELECT 1` from FR tables |

#### Step 3 — Generate organization RADIUS secret

| Action | Detail |
| :--- | :--- |
| Generate | Cryptographically random secret (≥ 32 bytes) |
| Encrypt | KMS envelope → `organizations.radius_secret_*` |
| **Not yet** | Full `nas` row (created when each **router** is bootstrapped, with `shortname=nas_identifier`) |
| Store clear for install step | Only in memory / tmp for writing `clients.conf` or dynamic clients SQL if using shared client |

**Single-org MVP FreeRADIUS client model (pick one, document in install):**

| Model | Behavior |
| :--- | :--- |
| **A. Dynamic clients (preferred)** | FreeRADIUS SQL `nas` table; each router bootstrap inserts NAS with org secret |
| **B. Shared client** | One client `0.0.0.0/0` or VPS-facing with org secret (weaker; only for lab) |

MVP production path: **Model A**.

#### Step 4 — Install and configure FreeRADIUS

| Sub-step | Detail |
| :--- | :--- |
| Install | `apt install freeradius freeradius-postgresql` **or** `docker compose up -d radius` with official/custom image |
| SQL module | Point `mods-available/sql` to local Postgres DSN (TLS off on localhost) |
| Enable modules | `sql`, `chap`/`mschap` as required for Hotspot |
| Sites | Enable `default` auth/acct; enable **CoA** / origin for hub-agent path |
| Clients | Empty dynamic via `nas` table **or** placeholder until first router |
| Dictionary | Ensure MikroTik VSAs present |
| Start | `systemctl enable --now freeradius` or container health |
| Verify | Process listening **UDP 1812/1813**; optional `radtest` against local loop with temp user |
| Inventory | Upsert `host_service_inventory` row `freeradius` healthy=true |
| Log | Append to provision job step `detail` |

If FreeRADIUS is already installed from a previous attempt: **re-render config**, restart, re-verify (idempotent).

#### Step 5 — Install and configure WireGuard hub

| Sub-step | Detail |
| :--- | :--- |
| Install | `apt install wireguard wireguard-tools` |
| Keypair | If `/etc/syntropy/wg/hub.key` missing → `wg genkey` / pubkey; else reuse |
| Interface | Create `wg-syntropy` (or `wg0`): `ListenPort=51820`, `PrivateKey=…`, address e.g. `10.66.0.1/24` |
| Sysctl | `net.ipv4.ip_forward=1` if hub routes mgmt subnet (mgmt-only; still required for some peer setups) |
| Firewall | UFW/nftables allow **UDP 51820** from world |
| Bring up | `wg-quick up` or `systemd-networkd` / `wg-quick@wg-syntropy` |
| Verify | `wg show` lists interface and listen port |
| Inventory | `host_service_inventory` wireguard healthy |
| **Dashboard wire-up** | Public key, endpoint host/port, subnet written to `org_network_profiles`; hub-agent will surface peer handshakes to the **control center UI** |

**WireGuard “with dashboard”** means:

1. **Platform control center** (Syntropy Admin → Routers / Network): live online/offline from handshake age (via hub-agent + DB `last_handshake_at`).  
2. Optional later: embed a lightweight WG status panel (not a separate product like WGDashboard unless chosen).  
3. hub-agent is the **source of truth for peers**; API polls or webhook-updates router status for the UI.

Private key **never** leaves the host (`wg_hub_private_key_ref` only).

#### Step 6 — Install and configure hub-agent

| Sub-step | Detail |
| :--- | :--- |
| Install | Binary under `/usr/local/bin/syntropy-hub-agent` or Docker |
| Config | `SYNTROPY_HUB_AGENT_TOKEN`, path to hub private key, WG interface name, listen `127.0.0.1:8090` |
| Integration | On peer upsert: `wg set` peer public key + allowed-ips |
| CoA | Send RADIUS CoA/DM toward router WG IP |
| Start | systemd enable --now |
| Verify | `GET http://127.0.0.1:8090/healthz` |
| Inventory | hub-agent healthy |

#### Step 7 — Persist org network profile (inventory for router onboarding)

Write/update `org_network_profiles`:

| Field | Example source |
| :--- | :--- |
| `wg_endpoint_host` | `SYNTROPY_PUBLIC_HOST` or detected public IPv4 |
| `wg_endpoint_port` | `51820` |
| `wg_hub_public_key` | From host pubkey file |
| `wg_hub_private_key_ref` | `file:///etc/syntropy/wg/hub.key` |
| `wg_subnet` | `10.66.0.0/24` (single-org MVP) |
| `wg_next_peer_octet` | `2` (`.1` = hub) |
| `radius_host` | Same public host/IP |
| `radius_auth_port` / `acct_port` | `1812` / `1813` |
| `hub_agent_base_url` | `http://127.0.0.1:8090` |
| `status` | still `provisioning` until verify |

#### Step 8 — End-to-end verification gate

| Check | Failure behavior |
| :--- | :--- |
| FreeRADIUS UDP bind | Fail job; step detail = journalctl snippet |
| WireGuard listen | Fail job |
| hub-agent health | Fail job |
| Postgres FR tables | Fail job |
| Optional: synthetic peer dry-run | Warn only |

All checks pass → `org_network_profiles.status = ready`, `provisioned_at = now()`.

#### Step 9 — Complete job & log owner in

| Action | Detail |
| :--- | :--- |
| Job | `status=ready`, `percent=100`, `finished_at` |
| Session | Issue JWT access + refresh for owner |
| Response / redirect | UI navigates to **org dashboard** |
| Audit | `audit_logs` action `org.provision.completed` |

### 7.3 What is intentionally **not** provisioned at org create

| Not created | Why |
| :--- | :--- |
| Seed organization | Forbidden |
| Default site | Owner creates when adding router (or one empty site **only if** product requires FK — prefer create site in router sheet) |
| Starter packages | Owner creates plans deliberately |
| Vouchers | After router online |
| Routers / WG peers | Router wizard |
| Payment provider keys | Owner settings |
| Agents | Later |

If a site row is required for UX convenience, it must be **named by the owner** on the create form (optional field “First site name”) — still not a silent seed.

### 7.4 Provisioner implementation notes

| Topic | Spec |
| :--- | :--- |
| **Who runs steps** | `services/api` or dedicated `syntropy-provisioner` with privilege to talk to docker/systemd (root or `syntropy` user in `docker` group) |
| **Privilege split** | Public API accepts form → enqueues job; privileged provisioner worker executes install steps |
| **Idempotency** | Each step checks “already configured?” before rewrite; safe to **Retry** from UI |
| **Timeout** | Soft 5–10 minutes max; UI shows last healthy step |
| **Logs** | Per-job log file `/var/log/syntropy/provision/{job_id}.log` + step `detail` in JSON |
| **Concurrency** | MVP: only one org provision at a time (mutex); queue others |
| **Rollback** | On failure, leave packages installed but `status=failed`; do not delete owner account so Retry works |

### 7.5 Sequence diagram

```
Owner browser          API                 Provisioner              Host (systemd/docker)
     │                  │                       │                         │
     │ POST create org  │                       │                         │
     │─────────────────►│ insert user+org       │                         │
     │                  │ job=queued            │                         │
     │◄──── job_id ─────│                       │                         │
     │                  │ notify/run ──────────►│                         │
     │ poll job         │                       │ install/configure FR ──►│
     │─────────────────►│                       │ install/configure WG ──►│
     │                  │                       │ start hub-agent ───────►│
     │                  │                       │ write org_network_profiles
     │                  │                       │ health checks ─────────►│
     │◄── steps/percent─│◄────── ready ─────────│                         │
     │                  │ issue JWT             │                         │
     │◄── dashboard ────│                       │                         │
```

### 7.6 After provision — how router onboarding uses the results

| Wizard need | Reads |
| :--- | :--- |
| WG endpoint in `.rsc` | `org_network_profiles.wg_endpoint_host:port` |
| Hub public key | `wg_hub_public_key` |
| RADIUS address/ports | `radius_host`, ports |
| RADIUS secret | Decrypt org envelope |
| New router tunnel IP | Atomic increment `wg_next_peer_octet` |
| Peer push | hub-agent (installed in step 6) |
| Online badge | hub-agent handshake → `routers.last_handshake_at` → **dashboard** |

---

## 8. Control center after login

### 8.1 First-run checklist (dashboard)

| Item | Done when |
| :--- | :--- |
| Organization ready | `org_network_profiles.status=ready` |
| First router online | ≥1 router handshake fresh |
| First plan | ≥1 active package |
| First voucher or payment path | voucher batch **or** payment provider configured |
| First sale | optional celebration |

### 8.2 Recommended empty states

1. **No routers:** big button **Onboard router** → Setup wizard.  
2. **Router online, no plans:** **Create plan** → then **Generate vouchers**.  
3. **Plans exist:** show portal link `/p/{slug}` and “test on phone”.

---

## 9. Router wizard → vouchers (post-provision)

### 9.1 Sequence

```
Dashboard
  → Add router (site auto or create site)
  → Setup wizard (Details → Provisioning → Wait Online → Network services)
  → Router status = online
  → Create Plan (duration, price, speed, sessions)
  → Generate vouchers (batch)
  → Sell / print / customer captive pay
```

### 9.2 Data dependencies

| Action | Requires from provision DB |
| :--- | :--- |
| Generate `.rsc` | `org_network_profiles` ready |
| Zero-touch URL | API public HTTPS on same VPS |
| Online detection | hub-agent / handshake updates on router row |
| Voucher redeem / pay | RADIUS provision writes to same Postgres FR sees |

---

## 10. API surface (MVP)

| Method | Path | Purpose |
| :--- | :--- | :--- |
| `POST` | `/v1/onboarding/organizations` | Create org + owner + start provision job |
| `GET` | `/v1/onboarding/jobs/{jobId}` | Progress for wait UI |
| `POST` | `/v1/onboarding/jobs/{jobId}/retry` | Idempotent retry |
| `POST` | `/v1/auth/login` | Existing users |
| `GET` | `/v1/orgs/me` | Dashboard bootstrap |
| `GET` | `/v1/orgs/me/network-profile` | Show endpoints (no private keys) |
| Existing | routers bootstrap, setup-state, network-config, packages, vouchers | Unchanged conceptually |

---

## 11. Frontend routes (MVP)

| Route | Auth | Purpose |
| :--- | :--- | :--- |
| `/` | Public | Homepage (HixNet-like) |
| `/get-started` | Public | Create organization form when `SYNTROPY_ALLOW_SIGNUP=1`; request-access panel otherwise (ADR 0013) |
| `/login` | Public | Login |
| `/onboarding/provisioning` | Progress token / session | Wait UI |
| `/admin` … | Owner/admin JWT | Control center |
| `/p/[slug]` | Public captive | Gate portal |

---

## 12. Host install (single VPS) — outline

1. Ubuntu 24.04 LTS, firewall: 22/80/443/tcp + 51820/udp + 1812-1813/udp.  
2. Install Docker (optional) + Compose **or** packages.  
3. Clone Syntropy monorepo; set env:

```bash
SYNTROPY_PUBLIC_HOST=app.yourdomain.com   # or bare IP for lab
SYNTROPY_PUBLIC_API_BASE=https://app.yourdomain.com
SYNTROPY_PUBLIC_PORTAL_BASE=https://app.yourdomain.com
SYNTROPY_DATABASE_URL=postgres://...
SYNTROPY_WG_HUB_PUBLIC_KEY=...            # from host init
SYNTROPY_WG_HUB_ENDPOINT=$PUBLIC_IP:51820
SYNTROPY_RADIUS_HOST=$PUBLIC_IP
SYNTROPY_RADIUS_AUTH_PORT=1812
SYNTROPY_RADIUS_ACCT_PORT=1813
```

4. `syntropy-host-init`: create WG interface, generate hub keys, write public key to env.  
5. Start compose/systemd stack; TLS via Caddy.  
6. `docker compose --profile tools run --rm provision-admin` → first org (Get started only when signup is open — ADR 0013).

---

## 13. Security (single box)

| Control | Spec |
| :--- | :--- |
| TLS | Mandatory on 443 |
| SSH | Keys only; no password |
| Secrets | JWT/KMS master keys in env files root-only |
| FR | Not exposed on HTTP; UDP only |
| Hub-agent | Bind `127.0.0.1` |
| Postgres | Local only |
| Bootstrap tokens | Time-limited path tokens (existing design) |
| Owner session | After provision ready only |

---

## 14. Success criteria (MVP)

1. Fresh VPS deploy has **zero** organizations (no seed).  
2. First org created by `provision-admin` on a locked host, or **Get started** when signup is open (ADR 0013).  
3. Progress UI completes with **FreeRADIUS installed/running**, **WireGuard hub up**, **hub-agent healthy**.  
4. `org_network_profiles.status=ready` with real endpoints + hub public key.  
5. Owner lands in **dashboard** authenticated.  
6. Router wizard uses **only DB inventory** for `.rsc`.  
7. MikroTik import → **online** (handshake visible in dashboard).  
8. Owner creates **plans/vouchers themselves** (none auto-seeded) → access works.  
9. Retry after failed provision is safe and idempotent.

---

## 15. Out of scope for this MVP (explicit)

| Deferred | Why |
| :--- | :--- |
| Seed / demo organization | Explicitly forbidden |
| Auto-created packages/vouchers | Owner-driven after router online |
| Multi-VPS / multi-region | Scale |
| Per-org Docker isolation (L2) | Single stack first |
| Railway split control plane | After one org live |
| Full HixNet ads / free trial / cashout | After core revenue path |

---

## 16. HixNet feature inventory (reference)

*(Unchanged product floor — implement after MVP path works.)*

**Network:** RouterOS API, WireGuard mesh, zero-touch `.rsc`, multi-router fleet, bandwidth/data limits, ISP bill tracking.  
**AAA:** FreeRADIUS, vouchers, Hotspot+PPPoE, free trial, sessions, accounting.  
**Billing:** Mobile money, wallets, cashout, multi-gateway, plans, transactions.  
**Portal:** Branding, pay-to-connect, voucher login, FTP portal, mobile-first.  
**Marketing:** Ads, SMS, broadcasts, print.  
**Analytics:** Revenue, live sessions, usage, plan performance, retention, sales reports.  
**Engagement models:** Software only · Infra+software · WaaS.

---

## 17. Implementation plan (ordered)

| PR | Deliverable |
| :--- | :--- |
| **PR-V1** | VPS compose/systemd stack: web, api, worker, postgres, freeradius, wg, hub-agent, Caddy |
| **PR-V2** | Homepage (HixNet-like) + Get started + Login routes |
| **PR-V3** | `POST /v1/onboarding/organizations` + provision job + steps in DB |
| **PR-V4** | Provisioning wait UI with live progress |
| **PR-V5** | Auto-login → org dashboard empty states |
| **PR-V6** | Wire bootstrap/wizard to `org_network_profiles` only |
| **PR-V7** | Soft-gate vouchers until ≥1 router online; first plan + voucher UX |
| **PR-V8** | Host init docs + one-command deploy script |

---

## 18. Relationship to earlier “split plane” design

| Earlier idea | MVP stance |
| :--- | :--- |
| Railway control + VPS edge | **Deferred.** MVP = all on VPS. |
| Per-org containers on provision | **Deferred.** Single shared WG/FR; org secrets in DB. |
| Multi-cluster IPAM | **Deferred.** One host, one subnet. |
| Edge orchestrator microservice | **In-process provisioner** inside API/worker for MVP. |

When a second org or second region is needed, revive L2 containers + orchestrator **without** rewriting the product flow (homepage → provision wait → dashboard → routers → vouchers).

---

## 19. Summary

**One VPS. No seed organization. Provisioning = real install + configure.**

1. Owner opens **homepage** → **Get started** (locked host: ops runs **provision-admin** instead — ADR 0013).  
2. Creates **their** organization (empty platform until then).  
3. **UI waits** while the provisioner **installs and configures FreeRADIUS, WireGuard hub (with dashboard status via hub-agent), hub-agent, AAA SQL, secrets, firewall**.  
4. Results are **recorded in Postgres** (`org_network_profiles`) for the router wizard.  
5. Owner is **logged into the control center**.  
6. **Onboards routers** → when **online** → creates **plans and vouchers** (not seeded).

That is the first production-ready Syntropy deployment path.

---

## Document history

| Date | Change |
| :--- | :--- |
| 2026-08-07 | Initial Railway-vs-UDP / multi-org VPS edge draft |
| 2026-08-07 | Rewrite MVP: single VPS; homepage → provision → dashboard → routers → vouchers |
| 2026-08-07 | **Provision = install/configure FR+WG+hub-agent; no seed org; detailed §7 owner-create sequence** |
