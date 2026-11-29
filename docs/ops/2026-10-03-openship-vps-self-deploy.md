# Deploy Syntropy on the existing OpenShip VPS

| Field | Value |
| :--- | :--- |
| **Date** | 2026-10-03 |
| **Server** | `169.58.144.247` (OpenShip server Syntropy, `ef0be0b0-41cf-4f9c-a51a-e0026e98615d`) |
| **Hostname** | `https://syntropy.com.ng` |
| **Manifest** | [`openship.json`](../../openship.json) |
| **Control plane** | OpenShip desktop on the operator machine (`http://127.0.0.1:59105`) |

Syntropy is a **new project** on the VPS that already runs OpenShip. Public HTTP is the OpenShip edge. This document does not replace [`deploy/vps/deploy.sh`](../../deploy/vps/deploy.sh) for a bare VPS. Do not run that script here: it starts Caddy on ports 80 and 443, which the edge already uses.

## Leave the other projects alone

The desktop app was not running while this was written, so this list is the last deploy recorded for this same control plane. Before changing anything, start OpenShip and list projects again (`openship project list` with the `desktop` context, or the dashboard).

| Project | Id | Hostnames |
| :--- | :--- | :--- |
| Jengre Petroleum | `proj_n4lJmt499sfIfrWT` | `jengrepetroleum.com`, `www.jengrepetroleum.com`, `api.jengrepetroleum.com` |
| AURIX | `proj_PRl46E5_Ex_8vB4m` | `aurix.169.58.144.247.sslip.io`, `api.169.58.144.247.sslip.io`, `files.169.58.144.247.sslip.io` |

Do not edit those projects, their domains, their env, or their volumes. Do not run `openship edge migrate` or `openship edge takeover`. The edge container `openship-edge` already owns host ports 80 and 443.

`syntropy.com.ng` is not one of those hostnames. DNS A (and `www`) should point at `169.58.144.247`.

## What the edge serves

The edge routes one hostname to one container port and issues the certificate. It does not split paths the way [`deploy/compose/Caddyfile`](../../deploy/compose/Caddyfile) does.

| Hostname | Where it goes |
| :--- | :--- |
| `syntropy.com.ng` | web container port 3000 (primary) |
| `www.syntropy.com.ng` | the same web port, serving the app |
| `admin.syntropy.com.ng` | admin container port 8080 (Vite system console) |

`www` is a project domain in `openship.json`, not a second endpoint on the web service. OpenShip allows one public hostname per container port on a service. A www row that only redirects is skipped by the edge and shows “Service not found”.

`admin.syntropy.com.ng` is a hostname on the admin service, not a path on `syntropy.com.ng`. DNS and the certificate are an OpenShip domain attach. Do not run `openship edge takeover`. The container publishes no host port and does not proxy `/v1`. The browser calls `https://api.syntropy.com.ng`.

The browser stays on `syntropy.com.ng`. Next proxies Core under that origin (`apps/web/next.config.ts`): `/v1`, `/healthz`, `/readyz`, `/docs`, `/bootstrap`, `/network-config`, `/hotspot`, and `/openapi.yaml` / `/openapi.json`. The rewrite target inside the project network is `http://api:8080`.

OpenShip does not accept a bare IP as a domain. Captive portal and router bootstrap use `https://syntropy.com.ng`.

Web publishes `127.0.0.1:3100:3000` only, so it does not take a public port. `3000`, `8080`, and `8081` on loopback were already used by Jengre and AURIX the last time those projects were deployed. Before the first deploy, confirm `3100` is free on the server (OpenShip server **Ports**, or `ss` over SSH). If it is taken, change the web `ports` entry in `openship.json` to another `127.0.0.1` port and keep container port `3000`.

API, worker, Postgres, and the admin console publish no host port. API, worker, and Postgres are reachable as `api`, `worker`, and `postgres` on this project’s network. The edge reaches the admin container on port 8080 by hostname.

RADIUS publishes `1812/udp` and `1813/udp` on the host. That is not an edge route. MikroTik sends accounting and auth there. Confirm nothing else is bound to those ports, or to UDP `51820`, before the first deploy.

## WireGuard and hub-agent

Deploying the OpenShip project starts the tunnel. You do not run a second command, and you do not copy the public key into the environment.

`hub-agent-image` builds the hub-agent image and exits. `wireguard-ensure` then runs [`deploy/openship/ensure-wireguard.sh`](../../deploy/openship/ensure-wireguard.sh) with the host Docker socket mounted. The script loads the WireGuard kernel module, starts `lscr.io/linuxserver/wireguard` as `syntropy-os-wireguard` with `NET_ADMIN`, and starts `syntropy-os-hub-agent` in that container’s network namespace. Both get `unless-stopped`, so a reboot brings them back. The next OpenShip deploy runs the script again: it keeps the key volume and replaces hub-agent only when the image changed.

OpenShip itself still cannot add `NET_ADMIN` (`deployServiceWorkload` does not set `CapAdd`). The ensure container is the piece that can, because it talks to the Docker socket. That socket can control every container on the VPS, so this service is the one exception to the project boundary. The script only creates `syntropy-os-wireguard` and `syntropy-os-hub-agent`.

Core calls `http://wireguard:8090`. When `SYNTROPY_WG_HUB_PUBLIC_KEY` is empty, bootstrap and onboarding read the live key from hub-agent. Set the env variable only when you want to pin a key yourself. UDP `51820` is published. TCP `8090` is not.

[`deploy/compose/docker-compose.openship-wireguard.yml`](../../deploy/compose/docker-compose.openship-wireguard.yml) is the same pair by hand, if a deploy ever drops the socket mount. The automatic path is the ensure service.

`PEERS=0` selects server mode with an empty peer list. The current image init (`init-wireguard-confs`) treats any non-empty `PEERS` as server mode and runs `seq 1 0`, which emits no peers. The first start writes `/config/wg_confs/wg0.conf` with no `[Peer]` blocks and stores the keypair at `/config/server/privatekey-server` and `/config/server/publickey-server`. Later starts keep that file when `SERVERURL`, `SERVERPORT`, and `INTERNAL_SUBNET` are unchanged. hub-agent adds MikroTik peers with `wg set` and restores them from `peers.json`. Those key filenames are what image `1.0.20260223-r0-ls121` writes. The older `/config/server/publickey` paths in the Dokploy and local compose files do not match this image.

`SYS_MODULE` and `/lib/modules` are optional. The image logs that they can be omitted when the WireGuard module is already loaded. Load it on the host once (`modprobe wireguard`) before the first start. Load `iptable_nat` the same way if the container log says the iptables modules are missing. The compose file does not grant `SYS_MODULE`.

If `wg-syntropy` is already up on this host and routers already use its key, stop that interface so UDP `51820` is free, then keep the same identity: after the volume exists, stop `syntropy-os-wireguard`, replace `/config/server/privatekey-server` with the host private key, delete `/config/wg_confs/wg0.conf` and `/config/.donoteditthisfile`, and start the container again. The init script generates a key only when `privatekey-server` is absent, and it rewrites `wg0.conf` when that file is missing. Copy `publickey-server` into `SYNTROPY_WG_HUB_PUBLIC_KEY`. Do not run [`deploy/wireguard/host-init.sh`](../../deploy/wireguard/host-init.sh) on this shared VPS.

## Manifest

[`openship.json`](../../openship.json) declares these services:

| Service | Image / build | Notes |
| :--- | :--- | :--- |
| postgres | `postgres:16-alpine` | Volume `pg_data`. First boot runs a copy of `deploy/compose/initdb/01-roles.sh`, stored in `advanced.files`. |
| postgres-roles | same image, `restart: no` | Runs a copy of `deploy/compose/pg-sync-roles.sh` once per deploy, then exits. |
| api | `services/api` | `/app/api`. No public hostname. |
| worker | `services/api` | `/app/worker`. |
| web | `apps/web` | `syntropy.com.ng`. Build args `NEXT_PUBLIC_SYNTROPY_API_BASE=same-origin` and `SYNTROPY_API_PROXY_TARGET=http://api:8080`. |
| web (admin host) | `apps/web` | `admin.syntropy.com.ng` is a second hostname on the same Next.js container (port 3000). Host routing serves `/platform` only. The browser calls the API same-origin through the `/v1` rewrite. |
| radius | `deploy/radius` | UDP `1812` and `1813`. |
| hub-agent-image | `services/hub-agent` | Builds the image, then exits. Entrypoint `/bin/true`. |
| wireguard-ensure | `deploy/openship` | One-shot. Mounts `/var/run/docker.sock` and starts the tunnel. |

Those two shell scripts are copied into `openship.json`. If either script changes, update the matching `advanced.files` entry before the next deploy.

`openship config validate` accepts this file. OpenShip does not expand `${VAR}` inside values. Secrets are not in the file. After the project is created, open each service and confirm the fields the file sets are still there, especially:

- postgres `advanced.files` contains `/docker-entrypoint-initdb.d/01-roles.sh`
- postgres-roles entrypoint is `/bin/sh` `-c`, command is `sh /pg-sync-roles.sh`, and `/pg-sync-roles.sh` is mounted
- worker command is `/app/worker` (the image default is `/app/api`)
- web host port is `127.0.0.1:3100`, container port `3000`
- admin has custom domain `admin.syntropy.com.ng`, container port 8080, and no host port
- radius ports are `1812:1812/udp` and `1813:1813/udp`
- `hub-agent-image` entrypoint is `/bin/true`
- `wireguard-ensure` has the volume `/var/run/docker.sock:/var/run/docker.sock`

Volume names are prefixed with the project slug. They do not overlap Jengre’s or AURIX’s volumes.

## Secrets to set in the project environment

Set these on the project (they are inherited by the services) before the first deploy. Generate them on the operator machine. Do not commit them.

| Key | Services that read it | Shape |
| :--- | :--- | :--- |
| `POSTGRES_PASSWORD` | postgres, postgres-roles (`PGPASSWORD` — set the same value under that name on postgres-roles) | superuser password |
| `POSTGRES_APP_PASSWORD` | postgres, postgres-roles | role `syntropy_app` |
| `POSTGRES_MIGRATE_PASSWORD` | postgres, postgres-roles | role `syntropy_migrate` |
| `POSTGRES_RADIUS_PASSWORD` | postgres, postgres-roles | role `syntropy_radius` |
| `SYNTROPY_DATABASE_URL` | api, worker | `postgres://syntropy_app:<app-password>@postgres:5432/syntropy?sslmode=disable` |
| `SYNTROPY_DATABASE_MIGRATE_URL` | api, worker | same host, user `syntropy_migrate` |
| `SYNTROPY_JWT_ACCESS_SECRET` | api, worker | at least 32 characters |
| `SYNTROPY_JWT_REFRESH_SECRET` | api, worker | at least 32 characters, different from the access secret |
| `SYNTROPY_KMS_MASTER_KEY_B64` | api, worker | standard base64 of 32 random bytes |
| `SYNTROPY_HUB_AGENT_TOKEN` | api, worker, and `syntropy-os-hub-agent` | shared bearer, not a placeholder |
| `SYNTROPY_RADIUS_SECRET` | api, worker, radius | at least 16 characters |
| `SYNTROPY_RADIUS_DB_PASSWORD` | radius | same value as `POSTGRES_RADIUS_PASSWORD` |
`SYNTROPY_WG_HUB_PUBLIC_KEY` is optional. Leave it empty and Core reads the key from the WireGuard container.

`SYNTROPY_HUB_AGENT_BASE_URL` is already `http://wireguard:8090` in the manifest. The alias exists once `wireguard-ensure` finishes.

postgres-roles connects as the superuser. Set `PGPASSWORD` on that service to `POSTGRES_PASSWORD`. The role passwords must be present on postgres and on postgres-roles or the role script exits.

Leave `SYNTROPY_SEED_ADMIN_EMAIL` and `SYNTROPY_SEED_ADMIN_PASSWORD` unset. Production refuses them.

Public values already in the manifest: `SYNTROPY_PUBLIC_API_BASE`, `SYNTROPY_PUBLIC_PORTAL_BASE`, and `SYNTROPY_PUBLIC_APP_BASE` are `https://syntropy.com.ng`. `SYNTROPY_CORS_ORIGINS` lists that host, `www`, and `https://admin.syntropy.com.ng`. `SYNTROPY_RADIUS_HOST` is `syntropy.com.ng`. `SYNTROPY_WG_HUB_ENDPOINT` is `syntropy.com.ng:51820`.

## Deploy

1. Start the OpenShip desktop app. Confirm the project list above, and that `syntropy.com.ng` / `www.syntropy.com.ng` are not already attached to another project.
2. Confirm loopback `3100` is free, and that UDP `1812`, `1813`, and `51820` are free. If `wg-syntropy` is listening on `51820`, bring that interface down before the first deploy, and follow the key-preserve steps above if routers already use that key.
3. Create a project from this repo (local folder; GitHub is not required). Target server `ef0be0b0-41cf-4f9c-a51a-e0026e98615d`. Point it at `openship.json`. Do not select Jengre or AURIX.
4. Set the secrets in the table above. Leave `SYNTROPY_WG_HUB_PUBLIC_KEY` empty.
5. Check the service rows against the manifest checks, including the Docker socket on `wireguard-ensure`.
6. Deploy. The project network, `pg_data`, WireGuard, and hub-agent come up from this one deploy. Allow UDP `1812`, `1813`, and `51820` if the host firewall does not already.

Do not run `docker compose -f deploy/compose/docker-compose.yml up` on this host. That file starts Caddy. Do not remove containers whose names start with `openship-` other than this project’s own `openship-<slug>-*` containers.

7. In the OpenShip UI, confirm `syntropy.com.ng` is the primary domain and `www.syntropy.com.ng` is a domain on port 3000 that serves the app. The `wireguard-ensure` log should end with `wireguard and hub-agent are up`.

## Checks

- `https://jengrepetroleum.com` still answers, and the AURIX hostnames still answer.
- `https://syntropy.com.ng/healthz` and `https://syntropy.com.ng/readyz` return success.
- `https://syntropy.com.ng/v1` reaches Core through the web origin.
- `https://syntropy.com.ng/bootstrap/`, `/hotspot/`, and `/network-config/` reach Core (a 404 from Core is fine; a Next 404 is not).
- `https://www.syntropy.com.ng` serves the app with a certificate, not the edge “Service not found” page.
- `docker ps` shows radius published as `1812/udp` and `1813/udp`, web published only on `127.0.0.1:3100`, and `syntropy-os-wireguard` published as `51820/udp` with no host mapping for `8090`.
- `docker exec syntropy-os-wireguard wg show wg0` shows listen port `51820`.
- From the api container, `http://wireguard:8090/internal/v1/wg/status` returns that same public key. The request needs the hub token.
- From the api container, `http://wireguard:8090/healthz` succeeds.
- TCP `8090` does not accept a connection from outside the VPS.
- The Postgres volume name contains this project’s slug, not `jengre` or `aurix`.

## Sources

- OpenShip compose import, and the rule that service rows are what a later deploy runs: [Compose & multi-service apps](https://openship.io/docs/guides/compose-multi-service)
- Edge owns ports 80 and 443 and routes by hostname: [The edge](https://openship.io/docs/guides/the-edge)
- `network_mode: host` is rejected by `parseComposeNamespace` in OpenShip CLI 0.8.0 (`openship` on this machine). `service:<name>` is accepted. `deployServiceWorkload` in that CLI sets `NetworkMode`, `PortBindings`, `Binds`, and resource limits, and does not set `CapAdd`, `Sysctls`, or `Devices`. `AdvancedSchema` rejects unknown keys.
- LinuxServer WireGuard: [`docker-wireguard` parameters](https://docs.linuxserver.io/images/docker-wireguard/). `NET_ADMIN` creates the interface. `SYS_MODULE` and `/lib/modules` are optional when the module is already loaded. Server mode is `PEERS` set to a number. The init script that implements `PEERS=0` is [`init-wireguard-confs`](https://github.com/linuxserver/docker-wireguard/blob/master/root/etc/s6-overlay/s6-rc.d/init-wireguard-confs/run). Image `1.0.20260223-r0-ls121` on this machine logged “Server mode is selected” with `PEERS=0` and wrote `privatekey-server` / `publickey-server`.
- UDP port strings are preserved by `parsePortBindings` in that same CLI (`1812:1812/udp` stays UDP).
- Jengre on this server is the working shape: one public origin, API on the project network, loopback host ports, Let’s Encrypt on the edge. See the Jengre `openship.json` for the field names this manifest follows.
