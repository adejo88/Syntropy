# Contabo VPS — deploy Syntropy (single box)

## Architecture

| Layer | When | How |
| :--- | :--- | :--- |
| Host WireGuard | Before/with deploy | **Native** on the VPS; deploy verifies (`--install-wg` if missing) |
| Docker stack | Platform deploy | `deploy/vps/deploy.sh` → Caddy (TLS) + web + api + worker + postgres + FreeRADIUS + hub-agent |
| Organization | Get started | **DB only** — inventory from env (no Docker from API) |
| Routers | Admin wizard | hub-agent + FreeRADIUS SQL + `.rsc` from inventory |

Public HTTP(S) is **only** Caddy on **80/443**. API and web are internal; FreeRADIUS UDP **1812/1813** and WireGuard UDP **51820** stay on the host.

## Automated deploy (recommended)

From your laptop:

```bash
# 1) Env
cp deploy/vps/env.example deploy/compose/.env
# set (production):
#   CADDY_SITE=syntropy.com.ng
#   CADDY_WWW_SITE=www.syntropy.com.ng
#   CADDY_CANONICAL_HOST=syntropy.com.ng
#   CADDY_IP_FALLBACK=169.58.144.247
#   CADDY_GLOBAL_OPTIONS=email ops@syntropy.com.ng
#   SYNTROPY_PUBLIC_*=https://syntropy.com.ng
#   SYNTROPY_PUBLIC_HOST=syntropy.com.ng
#   SYNTROPY_WG_HUB_PUBLIC_KEY=... # cat /etc/syntropy/wg/hub.pub on VPS
#   JWT, KMS, hub token, DB passwords
#   SYNTROPY_PROVISION_STRICT=1
#   SYNTROPY_BOOTSTRAP_ALLOW_ENV_FALLBACK=0
#   seed fields empty

# 2) DNS A syntropy.com.ng + www → VPS IPv4; open 80/443 TCP, 443/1812/1813/51820 UDP

# 3) Deploy
./deploy/vps/deploy.sh root@YOUR_VPS_IP

# If WireGuard missing once:
./deploy/vps/deploy.sh root@YOUR_VPS_IP --install-wg
```

Full details: [deploy/vps/README.md](../../deploy/vps/README.md).

## Manual path (on the VPS)

1. Ubuntu 22.04/24.04 + public IPv4  
2. Install Docker Engine + Compose plugin  
3. WireGuard interface up (`deploy/wireguard/host-init.sh` if needed)  
4. Copy repo + `deploy/compose/.env`  
5. Full stack:

```bash
docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d --build
```

6. Open `https://syntropy.com.ng/` → **Get started**

## Product path after deploy

1. Homepage → Get started (workspace + inventory)  
2. Control center  
3. Add router → Setup (uses `org_network_profiles`)  
4. Plans / vouchers when online  

## Security notes

- API has **no** docker.sock; org signup never starts containers  
- Edge (RADIUS + hub-agent) is started only by ops/deploy  
- Private WG key stays on host; public key in env/DB  
- hub-agent listens on **0.0.0.0:8090** (host network) so Docker can reach `host.docker.internal`; deploy **DROPs public 8090**
- Caddy Automatic HTTPS (Let's Encrypt / ZeroSSL) on `syntropy.com.ng`; api/web are not published on host ports
- HTTP on the raw VPS IPv4 stays as a captive-portal fallback until routers re-bootstrap the FQDN  
