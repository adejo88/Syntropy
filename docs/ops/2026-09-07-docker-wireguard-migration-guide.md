# Containerized Syntropy: All-in-One Docker Architecture, Local Dev Testing, & Dokploy Deployment Guide

**Document ID:** `OPS-2026-09-07-CONTAINERIZED-STACK`  
**Status:** Approved Architectural Blueprint  
**Environment Phase:** Experimental / Greenfield Development (Zero live data migration required)  
**Deployment Target:** Local Dev (Docker Desktop / Compose) & Production VPS via **Dokploy PaaS**  
**Image Reference:** [`lscr.io/linuxserver/wireguard:latest`](https://hub.docker.com/r/linuxserver/wireguard)  
**Related Documents:**
- [`ADR-0007: WireGuard CGNAT Fleet Management`](../adr/0007-wireguard-cgnat-fleet.md)
- [`ADR-0004: RADIUS-First Hybrid AAA`](../adr/0004-radius-first-hybrid-aaa.md)
- [`ADR-0008: VPS Edge Plane UDP Topology`](../adr/0008-vps-edge-plane-udp.md)
- [`Deploy Compose README`](../../deploy/compose/README.md)

---

## 1. Executive Summary & Project Context

Syntropy is currently in active experimental and pre-production development. Because this is a **greenfield setup with zero live production data to migrate**, our architectural objective is:

> **Package 100% of the Syntropy platform into Docker containers so developers can run, test, and verify the entire system end-to-end on their local development machines with a single command, and subsequently deploy the exact same stack to a VPS using Dokploy with zero friction.**

### The Core Architectural Shift
In previous iterations, WireGuard was installed directly onto the host VPS operating system via `apt install wireguard` and managed by a host `systemd` service (`wg-quick@wg-syntropy`). This created severe disadvantages:
1. **Broken Local Dev Experience:** Developers on macOS or Linux could not easily run or test the full stack locally because WireGuard was coupled to the host OS.
2. **Environment Drift:** The host VPS required manual bash provisioning scripts (`host-init.sh`, manual sysctl configuration, host key generation), complicating automated deployments.
3. **PaaS Incompatibility:** Modern self-hosted PaaS platforms like **Dokploy** or **Coolify** manage lifecycle and deployments through Docker Compose. A host-installed daemon breaks this model.

By moving WireGuard into the official [`linuxserver/wireguard`](https://hub.docker.com/r/linuxserver/wireguard) Docker container and pairing it with `hub-agent` using a **Pod / Sidecar Architecture**, the entire platform becomes 100% self-contained, reproducible, and ready for both local development and Dokploy production deployment.

---

## 2. Architectural Blueprint & Pod Sidecar Model

```
+---------------------------------------------------------------------------------------------------+
| HOST VPS (Dokploy) or LOCAL DEV MACHINE (Docker Desktop / Linux)                                  |
|                                                                                                   |
|  +---------------------------------------------------------------------------------------------+  |
|  | DOCKER NETWORK: syntropy (bridge)                                                           |  |
|  |                                                                                             |  |
|  |  +---------------------------------------------------------------------------------------+  |  |
|  |  | POD / NETWORK NAMESPACE: syntropy-wireguard                                            |  |  |
|  |  | Published Host Ports: 51820:51820/udp                                                  |  |  |
|  |  | Internal Network Aliases: wireguard, hub-agent                                        |  |  |
|  |  |                                                                                       |  |  |
|  |  |  +-------------------------------------+   +---------------------------------------+  |  |  |
|  |  |  | CONTAINER: syntropy-wireguard        |   | CONTAINER: syntropy-edge (hub-agent)  |  |  |  |
|  |  |  | Image: lscr.io/linuxserver/wireguard |   | network_mode: "service:wireguard"     |  |  |  |
|  |  |  | • Creates & manages 'wg0' iface     |   | • Shares network namespace with wg0   |  |  |  |
|  |  |  | • VPN Subnet: 10.0.0.1/24           |   | • Runs `wg set wg0 peer ...` directly |  |  |  |
|  |  |  | • PEERS=0 (Dynamic management)     |   | • Emits CoA UDP 3799 out wg0          |  |  |  |
|  |  |  | • Auto-seeds keypair in volume      |   | • Listens on internal 0.0.0.0:8090    |  |  |  |
|  |  |  +-------------------------------------+   +---------------------------------------+  |  |  |
|  |  +---------------------------------------------------------------------------------------+  |  |
|  |                              ^                                                              |  |
|  |                              | Internal HTTP (Port 8090 - Private to Docker network)        |  |
|  |                              v                                                              |  |
|  |  +--------------------------------------+   +--------------------------------------------+  |  |
|  |  | CONTAINER: syntropy-core (Go API)    |   | CONTAINER: syntropy-worker (Go Worker)     |  |  |
|  |  | • Port: 8080 (Internal)              |   | • Dispatches outbox CoA events to          |  |  |
|  |  | • SYNTROPY_HUB_AGENT_BASE_URL=       |   |   http://wireguard:8090/internal/v1/coa    |  |  |
|  |  |   http://wireguard:8090              |   |                                            |  |  |
|  |  +--------------------------------------+   +--------------------------------------------+  |  |
|  |                              ^                               ^                              |  |
|  |                              |                               |                              |  |
|  |  +--------------------------------------+   +--------------------------------------------+  |  |
|  |  | CONTAINER: syntropy-web (Next.js)    |   | CONTAINER: postgres (PostgreSQL 16)        |  |  |
|  |  | • Port: 3000 (Internal)              |   | • Port: 5432 (Internal)                    |  |  |
|  |  | • Proxies API requests to api:8080   |   | • Shared DB for API, Worker, & FreeRADIUS  |  |  |
|  |  +--------------------------------------+   +--------------------------------------------+  |  |
|  |                                                                                             |  |
|  |  +---------------------------------------------------------------------------------------+  |  |
|  |  | CONTAINER: syntropy-radius (FreeRADIUS 3.x)                                           |  |  |
|  |  | • Published Host Ports: 1812:1812/udp (Auth), 1813:1813/udp (Acct)                    |  |  |
|  |  | • Connects directly to postgres:5432 for authorization and accounting                   |  |  |
|  |  +---------------------------------------------------------------------------------------+  |  |
|  |                                                                                             |  |
|  |  +---------------------------------------------------------------------------------------+  |  |
|  |  | REVERSE PROXY LAYER (HTTP / HTTPS SSL)                                                |  |  |
|  |  | • In Local Dev: Caddy or direct host port mapping (3000 / 8080)                          |  |  |
|  |  | • In Production (Dokploy): Dokploy Traefik routes domains to web:3000 and api:8080     |  |  |
|  |  +---------------------------------------------------------------------------------------+  |  |
|  +---------------------------------------------------------------------------------------------+  |
+---------------------------------------------------------------------------------------------------+
                                  ^
                                  | WireGuard Tunnel (UDP 51820)
                                  v
+---------------------------------------------------------------------------------------------------+
| REMOTE MIKROTIK ROUTER FLEET                                                                      |
| • Connects to HOST:51820 via WireGuard                                                            |
| • Receives RADIUS CoA / Disconnect-Requests on 10.0.0.X:3799                                      |
+---------------------------------------------------------------------------------------------------+
```

---

## 3. Evaluation of Dokploy as the Deployment Platform

### What is Dokploy?
[Dokploy](https://dokploy.com/) is a self-hosted, open-source Platform as a Service (PaaS) built on top of Docker and Traefik. It acts as a modern, lightweight alternative to Coolify, Heroku, or Render.

### Why Dokploy is an Excellent Choice for Syntropy
1. **Zero Recurring SaaS Costs:** Runs entirely on your own VPS (Contabo, Hetzner, DigitalOcean, etc.).
2. **Native Docker Compose Support:** Dokploy can pull your GitHub repository and orchestrate your entire multi-container stack directly from `docker-compose.yml`.
3. **Automated Git Push-to-Deploy:** Any push to your `main` branch triggers an automated build and zero-downtime rolling reload.
4. **Unified Management Dashboard:** Live container logs, CPU/memory resource monitors, environment variable management, and automated PostgreSQL database backups to S3 are built-in.
5. **Standard Docker Under the Hood:** There is zero proprietary vendor lock-in. If you ever want to move away from Dokploy, your application remains standard Docker Compose.

---

### The 3 Critical Gotchas When Deploying Syntropy on Dokploy

#### 1. Always Deploy as a "Docker Compose" Project (Never as Individual "Applications")
In Dokploy, you can deploy services either as standalone "Applications" or as a **Docker Compose** project.
* **You MUST choose "Docker Compose".**
* **Why:** In Docker, when a container uses `network_mode: "service:wireguard"`, both containers must be created within the exact same Docker Compose project so Docker can orchestrate their lifecycle and network namespace sharing. Standalone Dokploy applications cannot bind to another application's network namespace.

#### 2. UDP Traffic (WireGuard & FreeRADIUS) Must Bypass Traefik
Dokploy uses Traefik as its default edge router. Traefik is primarily configured to route HTTP/HTTPS web traffic on ports 80 and 443.
* **Do NOT attempt to route WireGuard or FreeRADIUS through Traefik.**
* WireGuard (`51820/udp`) and FreeRADIUS (`1812/udp`, `1813/udp`) are raw, low-latency UDP protocols.
* **Solution:** Publish them directly to the host VPS via standard Docker Compose `ports`:
  ```yaml
  ports:
    - "51820:51820/udp"
    - "1812:1812/udp"
    - "1813:1813/udp"
  ```
  Docker daemon binds these ports directly to the VPS public IP address. MikroTik routers communicate directly with the container ports without Traefik intervention.

#### 3. Reverse Proxy Harmonization: Dokploy Traefik vs Caddy
* In local development, you can use **Caddy** (or direct port exposure) to access the app at `http://localhost:3000`.
* In production on Dokploy, **Dokploy's Traefik already occupies host ports 80 and 443** to manage automatic Let's Encrypt SSL certificates.
* **Solution for Dokploy:** Remove or disable Caddy in the Dokploy Compose file, and use Dokploy Traefik routing labels on the `web` and `api` services. Traefik will automatically issue SSL certificates and route:
  * `https://portal.yourdomain.com` $ightarrow$ `web:3000`
  * `https://api.yourdomain.com` $ightarrow$ `api:8080`

---

## 4. The 5 Core Architectural Pillars for Containerized WireGuard

To ensure the system never fails, whether running on your laptop or on a production VPS, the Docker stack must adhere to these five architectural rules:

### Pillar 1: Dynamic Peer Management (`PEERS=0`)
* **Problem:** By default, `linuxserver/wireguard` generates static client configs on startup based on the `PEERS` environment variable (e.g. `PEERS=1,2,3`). If left unconfigured, it rewrites `/config/wg_confs/wg0.conf` on every container reboot, deleting any dynamically added peers.
* **Solution:** Set `PEERS=0`. This disables consumer static peer generation. `hub-agent` dynamically injects MikroTik peers on demand via `wg set wg0 peer ...`. In addition, `hub-agent` stores all peer definitions in an append-only JSON file at `/var/lib/syntropy/hub-agent/peers.json` backed by a Docker named volume (`syntropy-hub-agent-data`). Upon reboot, `hub-agent` restores all registered peers automatically.

### Pillar 2: Hub Keypair Generation & Volume Persistence
* **Problem:** If the WireGuard container loses its keys across reboots, its public key will change, orphaning any configured MikroTik routers.
* **Solution:** WireGuard configuration and server keys are stored in a persistent Docker named volume (`syntropy-wireguard-config`). On initial container creation, WireGuard generates its private/public keypair once and persists it to `/config/server/privatekey` and `/config/server/publickey`. The keys persist across container restarts, image upgrades, and VPS reboots.

### Pillar 3: RADIUS CoA (UDP 3799) & Router Egress via Pod Sidecar
* **Problem:** When an admin disconnects a user or a voucher expires, the Go worker calls `hub-agent` to emit a RADIUS Disconnect-Request (RFC 3576 / 5176) to the MikroTik router's WireGuard IP (`10.0.0.X:3799`). If `hub-agent` runs in an isolated bridge container, it has no route to `10.0.0.0/24` and lacks access to the `wg0` interface.
* **Solution:** `hub-agent` uses `network_mode: "service:wireguard"`. It runs in the exact same network namespace as WireGuard. When `hub-agent` sends a UDP packet to `10.0.0.X:3799`, the Linux kernel routes it natively out through `wg0` across the tunnel directly to the router.

### Pillar 4: Internal Security (Zero Exposure of Port 8090)
* **Problem:** Previously, `hub-agent` ran with `network_mode: host` and listened on `0.0.0.0:8090`, requiring host firewall rules to prevent public access.
* **Solution:** Because `hub-agent` shares the `wireguard` container's network, and `wireguard` is attached to the internal `syntropy` Docker bridge network, port `8090` is accessible **only** to containers on the `syntropy` network (`api` and `worker`). Port 8090 is completely removed from the host network and cannot be accessed from the public internet.

### Pillar 5: Kernel Acceleration with Userspace Graceful Fallback
* **Problem:** High-volume hotspot routers require kernel-level WireGuard throughput.
* **Solution:** On Linux hosts and VPS instances, mount `/lib/modules:/lib/modules:ro` and grant capabilities `NET_ADMIN` and `SYS_MODULE`. The container uses the in-tree `wireguard.ko` kernel module. When running locally on macOS (Docker Desktop), the container automatically falls back to userspace `wireguard-go` inside the Docker Desktop Linux VM without crashing.

---

## 5. Phase 1: Local Dev Setup & Testing Guide

You can run and test the complete Syntropy platform on your local development machine (macOS, Windows with WSL2, or Linux) with Docker Compose.

### Step 5.1: Create Local Environment File
Navigate to `deploy/compose` and generate your local `.env` file:

```bash
cd deploy/compose
cp .env.example .env
```

Ensure your `.env` contains these local defaults:
```ini
# Environment
SYNTROPY_ENV=development
SYNTROPY_IMAGE_TAG=latest

# Database
POSTGRES_DB=syntropy
POSTGRES_SUPERUSER=postgres
POSTGRES_SUPERUSER_PASSWORD=syntropy_super_dev_secret
POSTGRES_APP_USER=syntropy_app
POSTGRES_APP_PASSWORD=syntropy_app_dev_secret
POSTGRES_MIGRATE_USER=syntropy_migrate
POSTGRES_MIGRATE_PASSWORD=syntropy_migrate_dev_secret
POSTGRES_RADIUS_USER=syntropy_radius
POSTGRES_RADIUS_PASSWORD=syntropy_radius_dev_secret

# Edge Control Plane & FreeRADIUS
SYNTROPY_HUB_AGENT_TOKEN=dev_hub_secret_token_1234567890
SYNTROPY_RADIUS_SECRET=testing123
SYNTROPY_PUBLIC_HOST=localhost
SYNTROPY_WG_HUB_ENDPOINT=localhost:51820
SYNTROPY_WG_SUBNET=10.0.0.0/24
SYNTROPY_HUB_AGENT_BASE_URL=http://wireguard:8090

# Seed Admin (Auto-created on first boot)
SYNTROPY_SEED_ADMIN_EMAIL=admin@syntropy.local
SYNTROPY_SEED_ADMIN_PASSWORD=AdminPassword123!
SYNTROPY_SEED_ADMIN_ORG="Dev Test Hotspot"
SYNTROPY_SEED_ADMIN_NAME="Dev Admin"
```

---

### Step 5.2: Local Development `docker-compose.local.yml`

This file builds all local code (`apps/web`, `services/api`, `services/hub-agent`, `deploy/radius`) and launches the entire stack on your local machine:

```yaml
# deploy/compose/docker-compose.local.yml
name: syntropy-local

networks:
  syntropy:
    name: syntropy-local-net
    driver: bridge

volumes:
  pg_data:
  radius_db:
  wireguard_config:
  hub_agent_data:

x-logging: &default-logging
  driver: "json-file"
  options:
    max-size: "10m"
    max-file: "3"

x-api-env: &api-env
  SYNTROPY_DATABASE_URL: postgres://${POSTGRES_APP_USER:-syntropy_app}:${POSTGRES_APP_PASSWORD:-syntropy_app_dev_secret}@postgres:5432/${POSTGRES_DB:-syntropy}?sslmode=disable
  SYNTROPY_DATABASE_MIGRATE_URL: postgres://${POSTGRES_MIGRATE_USER:-syntropy_migrate}:${POSTGRES_MIGRATE_PASSWORD:-syntropy_migrate_dev_secret}@postgres:5432/${POSTGRES_DB:-syntropy}?sslmode=disable
  SYNTROPY_HTTP_ADDR: ":8080"
  SYNTROPY_ENV: ${SYNTROPY_ENV:-development}
  SYNTROPY_PUBLIC_APP_BASE: ${SYNTROPY_PUBLIC_APP_BASE:-http://localhost:3000}
  SYNTROPY_PUBLIC_PORTAL_BASE: ${SYNTROPY_PUBLIC_PORTAL_BASE:-http://localhost:3000}
  SYNTROPY_PUBLIC_API_BASE: ${SYNTROPY_PUBLIC_API_BASE:-http://localhost:8088}
  SYNTROPY_PUBLIC_HOST: ${SYNTROPY_PUBLIC_HOST:-localhost}
  SYNTROPY_CORS_ORIGINS: ${SYNTROPY_CORS_ORIGINS:-http://localhost:3000,http://localhost:8080,http://localhost:8088}
  SYNTROPY_JWT_ACCESS_SECRET: ${SYNTROPY_JWT_ACCESS_SECRET:-dev_jwt_access_secret_must_be_32_chars_long!}
  SYNTROPY_JWT_REFRESH_SECRET: ${SYNTROPY_JWT_REFRESH_SECRET:-dev_jwt_refresh_secret_must_be_32_chars_long!}
  SYNTROPY_JWT_ACCESS_TTL: ${SYNTROPY_JWT_ACCESS_TTL:-15m}
  SYNTROPY_JWT_REFRESH_TTL: ${SYNTROPY_JWT_REFRESH_TTL:-168h}
  SYNTROPY_KMS_MASTER_KEY_B64: ${SYNTROPY_KMS_MASTER_KEY_B64:-nsEGetn3Ru/BB043ufmuedeO8zOeJ8QPdWg/9NjXv3g=}
  SYNTROPY_KMS_KEY_ID: ${SYNTROPY_KMS_KEY_ID:-local/dev}
  SYNTROPY_KMS_KEY_VERSION: ${SYNTROPY_KMS_KEY_VERSION:-1}
  SYNTROPY_LOG_LEVEL: ${SYNTROPY_LOG_LEVEL:-info}
  SYNTROPY_PAYSTACK_MOCK: ${SYNTROPY_PAYSTACK_MOCK:-1}
  SYNTROPY_COMMS_MOCK: ${SYNTROPY_COMMS_MOCK:-1}
  SYNTROPY_DOCS_PUBLIC: ${SYNTROPY_DOCS_PUBLIC:-1}
  SYNTROPY_JWT_ISSUER: ${SYNTROPY_JWT_ISSUER:-syntropy}
  SYNTROPY_JWT_AUDIENCE: ${SYNTROPY_JWT_AUDIENCE:-syntropy-api}
  SYNTROPY_WORKER_HEALTH_ADDR: ${SYNTROPY_WORKER_HEALTH_ADDR:-0.0.0.0:8081}
  SYNTROPY_RADIUS_HOST: radius
  SYNTROPY_RADIUS_AUTH_PORT: "1812"
  SYNTROPY_RADIUS_ACCT_PORT: "1813"
  SYNTROPY_RADIUS_SECRET: ${SYNTROPY_RADIUS_SECRET:-testing123}
  SYNTROPY_WG_HUB_ENDPOINT: ${SYNTROPY_WG_HUB_ENDPOINT:-localhost:51820}
  SYNTROPY_WG_HUB_PUBLIC_KEY: ${SYNTROPY_WG_HUB_PUBLIC_KEY:-DOodFbE1TMnlWGd8oxoDFYM6097IvielhkgVGReDol8=}
  SYNTROPY_WG_SUBNET: ${SYNTROPY_WG_SUBNET:-10.0.0.0/24}
  SYNTROPY_HUB_AGENT_BASE_URL: http://wireguard:8090
  SYNTROPY_HUB_AGENT_TOKEN: ${SYNTROPY_HUB_AGENT_TOKEN:-dev_hub_secret_token_1234567890}
  SYNTROPY_SEED_ADMIN_EMAIL: ${SYNTROPY_SEED_ADMIN_EMAIL:-admin@syntropy.local}
  SYNTROPY_SEED_ADMIN_PASSWORD: ${SYNTROPY_SEED_ADMIN_PASSWORD:-AdminPassword123!}
  SYNTROPY_SEED_ADMIN_ORG: ${SYNTROPY_SEED_ADMIN_ORG:-Dev Test Hotspot}
  SYNTROPY_SEED_ADMIN_NAME: ${SYNTROPY_SEED_ADMIN_NAME:-Dev Admin}
  SYNTROPY_PROVISION_STRICT: "0"
  SYNTROPY_BOOTSTRAP_ALLOW_ENV_FALLBACK: "1"

services:
  postgres:
    image: postgres:16-alpine
    container_name: syntropy-dev-postgres
    restart: unless-stopped
    environment:
      POSTGRES_DB: ${POSTGRES_DB:-syntropy}
      POSTGRES_USER: ${POSTGRES_SUPERUSER:-postgres}
      POSTGRES_PASSWORD: ${POSTGRES_SUPERUSER_PASSWORD}
    volumes:
      - pg_data:/var/lib/postgresql/data
      - ./initdb:/docker-entrypoint-initdb.d:ro
    ports:
      - "5433:5432" # Accessible locally for debugging via DBeaver / TablePlus
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_SUPERUSER:-postgres} -d ${POSTGRES_DB:-syntropy}"]
      interval: 5s
      timeout: 3s
      retries: 10
    networks: [syntropy]
    logging: *default-logging

  postgres-roles:
    image: postgres:16-alpine
    restart: "no"
    environment:
      PGHOST: postgres
      PGUSER: ${POSTGRES_SUPERUSER:-postgres}
      PGPASSWORD: ${POSTGRES_SUPERUSER_PASSWORD}
      PGDATABASE: ${POSTGRES_DB:-syntropy}
      POSTGRES_APP_USER: ${POSTGRES_APP_USER:-syntropy_app}
      POSTGRES_APP_PASSWORD: ${POSTGRES_APP_PASSWORD}
      POSTGRES_MIGRATE_USER: ${POSTGRES_MIGRATE_USER:-syntropy_migrate}
      POSTGRES_MIGRATE_PASSWORD: ${POSTGRES_MIGRATE_PASSWORD}
      POSTGRES_RADIUS_USER: ${POSTGRES_RADIUS_USER:-syntropy_radius}
      POSTGRES_RADIUS_PASSWORD: ${POSTGRES_RADIUS_PASSWORD}
    volumes:
      - ./pg-sync-roles.sh:/pg-sync-roles.sh:ro
    entrypoint: ["/bin/sh", "/pg-sync-roles.sh"]
    depends_on:
      postgres:
        condition: service_healthy
    networks: [syntropy]

  api:
    build:
      context: ../../services/api
      dockerfile: Dockerfile
    container_name: syntropy-dev-api
    restart: unless-stopped
    command: ["/app/api"]
    environment:
      <<: *api-env
    ports:
      - "${SYNTROPY_DEV_API_PORT:-8088}:8080"
    depends_on:
      postgres:
        condition: service_healthy
      postgres-roles:
        condition: service_completed_successfully
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 5s
      timeout: 3s
      retries: 10
    networks: [syntropy]
    logging: *default-logging

  worker:
    build:
      context: ../../services/api
      dockerfile: Dockerfile
    container_name: syntropy-dev-worker
    restart: unless-stopped
    command: ["/app/worker"]
    environment:
      <<: *api-env
    depends_on:
      postgres:
        condition: service_healthy
      api:
        condition: service_healthy
    networks: [syntropy]
    logging: *default-logging

  web:
    build:
      context: ../../apps/web
      dockerfile: Dockerfile
      args:
        NEXT_PUBLIC_SYNTROPY_API_BASE: same-origin
        SYNTROPY_API_PROXY_TARGET: http://api:8080
    container_name: syntropy-dev-web
    restart: unless-stopped
    ports:
      - "3000:3000"
    environment:
      NODE_ENV: production
      NEXT_PUBLIC_SYNTROPY_API_BASE: same-origin
      SYNTROPY_API_PROXY_TARGET: http://api:8080
    depends_on:
      api:
        condition: service_healthy
    networks: [syntropy]
    logging: *default-logging

  wireguard:
    image: lscr.io/linuxserver/wireguard:latest
    container_name: syntropy-dev-wireguard
    restart: unless-stopped
    cap_add:
      - NET_ADMIN
      - SYS_MODULE
    environment:
      - PUID=1000
      - PGID=1000
      - TZ=UTC
      - SERVERURL=localhost
      - SERVERPORT=51820
      - PEERS=0
      - PEERDNS=auto
      - INTERNAL_SUBNET=10.0.0.0/24
      - ALLOWEDIPS=0.0.0.0/0
      - LOG_CONFS=true
    volumes:
      - wireguard_config:/config
    ports:
      - "51820:51820/udp"
    sysctls:
      - net.ipv4.conf.all.src_valid_mark=1
      - net.ipv4.ip_forward=1
    networks:
      syntropy:
        aliases:
          - wireguard
          - hub-agent
    logging: *default-logging

  hub-agent:
    build:
      context: ../../services/hub-agent
      dockerfile: Dockerfile
    container_name: syntropy-dev-hub-agent
    restart: unless-stopped
    network_mode: "service:wireguard"
    depends_on:
      wireguard:
        condition: service_started
    environment:
      SYNTROPY_HUB_AGENT_ADDR: "0.0.0.0:8090"
      SYNTROPY_HUB_AGENT_TOKEN: ${SYNTROPY_HUB_AGENT_TOKEN}
      SYNTROPY_HUB_AGENT_INSECURE_LAB: "1" # Allows running in dev without hardware router
      SYNTROPY_ENV: development
      SYNTROPY_WG_APPLY_HOST: "1"
      SYNTROPY_WG_INTERFACE: "wg0"
      SYNTROPY_WG_HUB_PUBLIC_KEY_FILE: /config/server/publickey
      SYNTROPY_WG_HUB_PRIVATE_KEY_FILE: /config/server/privatekey
      SYNTROPY_PEERS_PERSIST_PATH: /var/lib/syntropy/hub-agent/peers.json
    volumes:
      - wireguard_config:/config:ro
      - hub_agent_data:/var/lib/syntropy/hub-agent
    logging: *default-logging

  radius:
    platform: linux/amd64
    build:
      context: ../radius
      dockerfile: Dockerfile
    container_name: syntropy-dev-radius
    restart: unless-stopped
    environment:
      SYNTROPY_RADIUS_DB_HOST: postgres
      SYNTROPY_RADIUS_DB_PORT: "5432"
      SYNTROPY_RADIUS_DB_NAME: ${POSTGRES_DB:-syntropy}
      SYNTROPY_RADIUS_DB_USER: ${POSTGRES_RADIUS_USER:-syntropy_radius}
      SYNTROPY_RADIUS_DB_PASSWORD: ${POSTGRES_RADIUS_PASSWORD}
      SYNTROPY_RADIUS_SECRET: ${SYNTROPY_RADIUS_SECRET}
    ports:
      - "1812:1812/udp"
      - "1813:1813/udp"
    depends_on:
      postgres:
        condition: service_healthy
      postgres-roles:
        condition: service_completed_successfully
      api:
        condition: service_healthy
    networks: [syntropy]
    logging: *default-logging
```

---

### Step 5.3: Run the Local Dev Stack

Start all services with a single command:
```bash
docker compose -f deploy/compose/docker-compose.local.yml --env-file deploy/compose/.env up -d --build
```

### Step 5.4: End-to-End Local Verification Checklist

Verify every component locally:

1. **Check Container Health Status:**
   ```bash
   docker compose -f deploy/compose/docker-compose.local.yml ps
   ```
   All services should report `Up` or `Up (healthy)`.

2. **Verify Go Core API & Database Migration:**
   ```bash
   curl -i http://localhost:8080/healthz
   # Expected: HTTP/1.1 200 OK
   # {"status":"ok","time":"..."}
   ```

3. **Verify Next.js Web Admin & Captive Portal:**
   * Open your browser to `http://localhost:3000`.
   * Log in using the seeded administrator credentials:
     * **Email:** `admin@syntropy.local`
     * **Password:** `AdminPassword123!`
   * Navigate to **Settings** $ightarrow$ **Branding** and test the live captive portal preview.
   * Navigate to **Vouchers** and test generating a batch of vouchers.

4. **Verify WireGuard VPN Hub & Hub-Agent:**
   ```bash
   # Check WireGuard interface inside container
   docker exec syntropy-dev-wireguard wg show wg0
   
   # Check Hub-Agent status
   curl -i http://localhost:8080/healthz
   docker exec syntropy-dev-api wget -qO- http://wireguard:8090/healthz
   ```

5. **Stop / Clean Up Dev Stack:**
   ```bash
   # To stop containers
   docker compose -f deploy/compose/docker-compose.local.yml down
   
   # To reset all database and WireGuard volumes for a clean slate
   docker compose -f deploy/compose/docker-compose.local.yml down -v
   ```

---

## 6. Phase 2: Dokploy Production VPS Deployment Guide

Once you have verified the platform on your local machine, deploying to production with Dokploy takes under 15 minutes.

### Step 6.1: Dokploy VPS Prerequisites

On your fresh VPS (e.g. Ubuntu 22.04 / 24.04 LTS):

1. **Install Dokploy:**
   ```bash
   curl -sSL https://dokploy.com/install.sh | sh
   ```
   Dokploy UI will become available at `http://YOUR_VPS_IP:3000`.

2. **Configure Host Kernel Forwarding:**
   ```bash
   echo "net.ipv4.ip_forward=1" | sudo tee -a /etc/sysctl.d/99-syntropy.conf
   sudo sysctl -p /etc/sysctl.d/99-syntropy.conf
   ```

3. **Configure VPS Firewall (UFW):**
   ```bash
   # SSH & Dokploy Admin UI
   sudo ufw allow 22/tcp
   sudo ufw allow 3000/tcp comment 'Dokploy Web UI'
   
   # HTTP / HTTPS (Handled by Dokploy Traefik)
   sudo ufw allow 80/tcp
   sudo ufw allow 443/tcp
   
   # Low-level Edge UDP Services (Bypass Traefik)
   sudo ufw allow 51820/udp comment 'Syntropy WireGuard Hub'
   sudo ufw allow 1812/udp comment 'Syntropy FreeRADIUS Auth'
   sudo ufw allow 1813/udp comment 'Syntropy FreeRADIUS Acct'
   
   sudo ufw enable
   ```

---

### Step 6.2: Production Dokploy Compose Configuration (`docker-compose.dokploy.yml`)

This configuration integrates with Dokploy's Traefik reverse proxy to provide automatic HTTPS for your domains:

```yaml
# deploy/compose/docker-compose.dokploy.yml
name: syntropy-production

networks:
  dokploy-network:
    external: true
  syntropy:
    name: syntropy-prod-net
    driver: bridge

volumes:
  syntropy_pg_data:
  syntropy_wireguard_config:
  syntropy_hub_agent_data:

x-logging: &default-logging
  driver: "json-file"
  options:
    max-size: "20m"
    max-file: "5"

x-api-env: &api-env
  DATABASE_URL: postgres://${POSTGRES_APP_USER:-syntropy_app}:${POSTGRES_APP_PASSWORD}@postgres:5432/${POSTGRES_DB:-syntropy}?sslmode=disable
  MIGRATE_DATABASE_URL: postgres://${POSTGRES_MIGRATE_USER:-syntropy_migrate}:${POSTGRES_MIGRATE_PASSWORD}@postgres:5432/${POSTGRES_DB:-syntropy}?sslmode=disable
  SYNTROPY_ENV: production
  SYNTROPY_PORT: "8080"
  SYNTROPY_PUBLIC_APP_BASE: https://${SYNTROPY_DOMAIN_PORTAL}
  SYNTROPY_PUBLIC_API_BASE: https://${SYNTROPY_DOMAIN_API}
  SYNTROPY_HUB_AGENT_BASE_URL: http://wireguard:8090
  SYNTROPY_HUB_AGENT_TOKEN: ${SYNTROPY_HUB_AGENT_TOKEN}
  SYNTROPY_RADIUS_HOST: ${SYNTROPY_PUBLIC_HOST}
  SYNTROPY_RADIUS_AUTH_PORT: "1812"
  SYNTROPY_RADIUS_ACCT_PORT: "1813"
  SYNTROPY_RADIUS_SECRET: ${SYNTROPY_RADIUS_SECRET}
  SYNTROPY_WG_HUB_ENDPOINT: ${SYNTROPY_PUBLIC_HOST}:51820
  SYNTROPY_WG_SUBNET: ${SYNTROPY_WG_SUBNET:-10.0.0.0/24}
  SYNTROPY_SEED_ADMIN_EMAIL: ${SYNTROPY_SEED_ADMIN_EMAIL}
  SYNTROPY_SEED_ADMIN_PASSWORD: ${SYNTROPY_SEED_ADMIN_PASSWORD}
  SYNTROPY_SEED_ADMIN_ORG: ${SYNTROPY_SEED_ADMIN_ORG}
  SYNTROPY_SEED_ADMIN_NAME: ${SYNTROPY_SEED_ADMIN_NAME}
  SYNTROPY_PROVISION_STRICT: "1"

services:
  postgres:
    image: postgres:16-alpine
    container_name: syntropy-postgres
    restart: unless-stopped
    environment:
      POSTGRES_DB: ${POSTGRES_DB:-syntropy}
      POSTGRES_USER: ${POSTGRES_SUPERUSER:-postgres}
      POSTGRES_PASSWORD: ${POSTGRES_SUPERUSER_PASSWORD}
    volumes:
      - syntropy_pg_data:/var/lib/postgresql/data
      - ./initdb:/docker-entrypoint-initdb.d:ro
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_SUPERUSER:-postgres} -d ${POSTGRES_DB:-syntropy}"]
      interval: 5s
      timeout: 3s
      retries: 10
    networks: [syntropy]
    logging: *default-logging

  postgres-roles:
    image: postgres:16-alpine
    restart: "no"
    environment:
      PGHOST: postgres
      PGUSER: ${POSTGRES_SUPERUSER:-postgres}
      PGPASSWORD: ${POSTGRES_SUPERUSER_PASSWORD}
      PGDATABASE: ${POSTGRES_DB:-syntropy}
      POSTGRES_APP_USER: ${POSTGRES_APP_USER:-syntropy_app}
      POSTGRES_APP_PASSWORD: ${POSTGRES_APP_PASSWORD}
      POSTGRES_MIGRATE_USER: ${POSTGRES_MIGRATE_USER:-syntropy_migrate}
      POSTGRES_MIGRATE_PASSWORD: ${POSTGRES_MIGRATE_PASSWORD}
      POSTGRES_RADIUS_USER: ${POSTGRES_RADIUS_USER:-syntropy_radius}
      POSTGRES_RADIUS_PASSWORD: ${POSTGRES_RADIUS_PASSWORD}
    volumes:
      - ./pg-sync-roles.sh:/pg-sync-roles.sh:ro
    entrypoint: ["/bin/sh", "/pg-sync-roles.sh"]
    depends_on:
      postgres:
        condition: service_healthy
    networks: [syntropy]

  api:
    build:
      context: ../../services/api
      dockerfile: Dockerfile
    container_name: syntropy-api
    restart: unless-stopped
    command: ["/app/api"]
    environment:
      <<: *api-env
    depends_on:
      postgres:
        condition: service_healthy
      postgres-roles:
        condition: service_completed_successfully
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 10s
      timeout: 3s
      retries: 8
    networks:
      - syntropy
      - dokploy-network
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.syntropy-api.rule=Host(`${SYNTROPY_DOMAIN_API}`)"
      - "traefik.http.routers.syntropy-api.entrypoints=websecure"
      - "traefik.http.routers.syntropy-api.tls.certresolver=letsencrypt"
      - "traefik.http.services.syntropy-api.loadbalancer.server.port=8080"
    logging: *default-logging

  worker:
    build:
      context: ../../services/api
      dockerfile: Dockerfile
    container_name: syntropy-worker
    restart: unless-stopped
    command: ["/app/worker"]
    environment:
      <<: *api-env
    depends_on:
      postgres:
        condition: service_healthy
      api:
        condition: service_healthy
    networks: [syntropy]
    logging: *default-logging

  web:
    build:
      context: ../../apps/web
      dockerfile: Dockerfile
      args:
        NEXT_PUBLIC_SYNTROPY_API_BASE: https://${SYNTROPY_DOMAIN_API}
        SYNTROPY_API_PROXY_TARGET: http://api:8080
    container_name: syntropy-web
    restart: unless-stopped
    environment:
      NODE_ENV: production
      NEXT_PUBLIC_SYNTROPY_API_BASE: https://${SYNTROPY_DOMAIN_API}
      SYNTROPY_API_PROXY_TARGET: http://api:8080
    depends_on:
      api:
        condition: service_healthy
    networks:
      - syntropy
      - dokploy-network
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.syntropy-web.rule=Host(`${SYNTROPY_DOMAIN_PORTAL}`)"
      - "traefik.http.routers.syntropy-web.entrypoints=websecure"
      - "traefik.http.routers.syntropy-web.tls.certresolver=letsencrypt"
      - "traefik.http.services.syntropy-web.loadbalancer.server.port=3000"
    logging: *default-logging

  wireguard:
    image: lscr.io/linuxserver/wireguard:latest
    container_name: syntropy-wireguard
    restart: unless-stopped
    cap_add:
      - NET_ADMIN
      - SYS_MODULE
    environment:
      - PUID=1000
      - PGID=1000
      - TZ=Africa/Lagos
      - SERVERURL=${SYNTROPY_PUBLIC_HOST}
      - SERVERPORT=51820
      - PEERS=0
      - PEERDNS=auto
      - INTERNAL_SUBNET=${SYNTROPY_WG_SUBNET:-10.0.0.0/24}
      - ALLOWEDIPS=0.0.0.0/0
      - LOG_CONFS=true
    volumes:
      - syntropy_wireguard_config:/config
      - /lib/modules:/lib/modules:ro
    ports:
      - "51820:51820/udp"
    sysctls:
      - net.ipv4.conf.all.src_valid_mark=1
      - net.ipv4.ip_forward=1
    networks:
      syntropy:
        aliases:
          - wireguard
          - hub-agent
    logging: *default-logging

  hub-agent:
    build:
      context: ../../services/hub-agent
      dockerfile: Dockerfile
    container_name: syntropy-edge
    restart: unless-stopped
    network_mode: "service:wireguard"
    depends_on:
      wireguard:
        condition: service_started
    environment:
      SYNTROPY_HUB_AGENT_ADDR: "0.0.0.0:8090"
      SYNTROPY_HUB_AGENT_TOKEN: ${SYNTROPY_HUB_AGENT_TOKEN}
      SYNTROPY_HUB_AGENT_INSECURE_LAB: "0"
      SYNTROPY_ENV: production
      SYNTROPY_WG_APPLY_HOST: "1"
      SYNTROPY_WG_INTERFACE: "wg0"
      SYNTROPY_WG_HUB_PUBLIC_KEY_FILE: /config/server/publickey
      SYNTROPY_WG_HUB_PRIVATE_KEY_FILE: /config/server/privatekey
      SYNTROPY_PEERS_PERSIST_PATH: /var/lib/syntropy/hub-agent/peers.json
    volumes:
      - syntropy_wireguard_config:/config:ro
      - syntropy_hub_agent_data:/var/lib/syntropy/hub-agent
    logging: *default-logging

  radius:
    platform: linux/amd64
    build:
      context: ../radius
      dockerfile: Dockerfile
    container_name: syntropy-radius
    restart: unless-stopped
    environment:
      SYNTROPY_RADIUS_DB_HOST: postgres
      SYNTROPY_RADIUS_DB_PORT: "5432"
      SYNTROPY_RADIUS_DB_NAME: ${POSTGRES_DB:-syntropy}
      SYNTROPY_RADIUS_DB_USER: ${POSTGRES_RADIUS_USER:-syntropy_radius}
      SYNTROPY_RADIUS_DB_PASSWORD: ${POSTGRES_RADIUS_PASSWORD}
      SYNTROPY_RADIUS_SECRET: ${SYNTROPY_RADIUS_SECRET}
    ports:
      - "1812:1812/udp"
      - "1813:1813/udp"
    depends_on:
      postgres:
        condition: service_healthy
      postgres-roles:
        condition: service_completed_successfully
      api:
        condition: service_healthy
    networks: [syntropy]
    logging: *default-logging
```

---

### Step 6.3: Deploying in the Dokploy UI

1. **Log in to Dokploy:** Open `http://YOUR_VPS_IP:3000` and finish the initial admin account setup.
2. **Create a Project:** Click **Create Project** $ightarrow$ Name it `Syntropy`.
3. **Add a Compose Service:** Inside the project, click **Create Service** $ightarrow$ Select **Compose**.
4. **Connect Source Control:**
   * Choose **GitHub / GitLab** (or Raw Git).
   * Enter your repository URL and branch (`main`).
   * Set the Compose Path to: `deploy/compose/docker-compose.dokploy.yml`.
5. **Set Environment Variables:**
   Navigate to the **Environment** tab in Dokploy and enter your production variables:
   ```ini
   SYNTROPY_DOMAIN_PORTAL=hotspot.yourdomain.com
   SYNTROPY_DOMAIN_API=api.yourdomain.com
   SYNTROPY_PUBLIC_HOST=YOUR_VPS_IP_OR_DNS
   SYNTROPY_HUB_AGENT_TOKEN=your-random-high-entropy-token
   SYNTROPY_RADIUS_SECRET=your-random-radius-secret
   POSTGRES_SUPERUSER_PASSWORD=your-secure-postgres-password
   POSTGRES_APP_PASSWORD=your-secure-app-password
   POSTGRES_MIGRATE_PASSWORD=your-secure-migrate-password
   POSTGRES_RADIUS_PASSWORD=your-secure-radius-password
   SYNTROPY_SEED_ADMIN_EMAIL=admin@yourdomain.com
   SYNTROPY_SEED_ADMIN_PASSWORD=YourAdminPassword123!
   SYNTROPY_SEED_ADMIN_ORG=Production Venue
   SYNTROPY_SEED_ADMIN_NAME=Super Admin
   ```
6. **Deploy:** Click **Deploy**. Dokploy will pull the code, build the images, launch the containers, and Traefik will automatically provision SSL certificates.

---

## 7. Day-2 Operations & Diagnostic Matrix

### Useful CLI Commands (Local & Dokploy)

| Operation | Command |
| :--- | :--- |
| **Check WireGuard Status & Peers** | `docker exec syntropy-wireguard wg show wg0` |
| **Inspect Hub-Agent Peers DB** | `docker exec syntropy-edge cat /var/lib/syntropy/hub-agent/peers.json` |
| **Test CoA Connectivity to Router** | `docker exec syntropy-edge ping -c 3 10.0.0.X` |
| **View Hub-Agent Logs** | `docker logs -f syntropy-edge` |
| **View WireGuard Logs** | `docker logs -f syntropy-wireguard` |
| **View FreeRADIUS Logs** | `docker logs -f syntropy-radius` |
| **Check Core API Health** | `docker exec syntropy-api wget -qO- http://127.0.0.1:8080/healthz` |

---

### Diagnostic Troubleshooting Matrix

| Symptom | Probable Cause | Immediate Fix |
| :--- | :--- | :--- |
| **Dokploy build fails with `dokploy-network not found`** | Dokploy's default Traefik network was not created. | Run `docker network create dokploy-network` on the VPS. |
| **WireGuard fails with `bind: address already in use`** | A host WireGuard instance (`wg-quick`) is active on the VPS. | Run `sudo systemctl stop wg-quick@wg-syntropy && sudo systemctl disable wg-quick@wg-syntropy`. |
| **MikroTik router cannot handshake with WireGuard** | Port `51820/udp` is blocked by VPS provider firewall or UFW. | Run `sudo ufw allow 51820/udp` and open UDP 51820 in your cloud provider security group. |
| **FreeRADIUS accounting drops requests** | Port `1813/udp` is blocked or RADIUS secret mismatch. | Verify `SYNTROPY_RADIUS_SECRET` in `.env` matches the secret generated in router `.rsc`. |
| **RADIUS CoA / Disconnect-Requests timeout** | `hub-agent` was not deployed with `network_mode: "service:wireguard"`. | Ensure `hub-agent` shares the `wireguard` network namespace so it routes packets over `wg0`. |
| **Local dev on Mac reports WireGuard kernel error** | Docker Desktop on Mac doesn't expose host kernel modules. | `linuxserver/wireguard` automatically falls back to userspace `wireguard-go`. In local dev, set `SYNTROPY_HUB_AGENT_INSECURE_LAB=1`. |
| **`image platform (linux/amd64) does not match host (linux/arm64/v8)`** | Running on Apple Silicon Mac (M1-M5); FreeRADIUS base image is x86_64 only. | Add `platform: linux/amd64` to the `radius` service. Docker Desktop runs it seamlessly via Rosetta 2 / emulation. |
| **`Bind for 0.0.0.0:8080 failed: port is already allocated`** | Another process or container on your Mac is occupying port 8080. | Stop the conflicting container with `docker stop $(docker ps -q --filter "publish=8080")` or use `${SYNTROPY_DEV_API_PORT:-8088}:8080`. |
