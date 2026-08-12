# Single-VPS deploy (Contabo)

## Architecture

| Layer | Lifecycle |
| :--- | :--- |
| Host WireGuard | Pre-installed; deploy verifies (`--install-wg` optional) |
| Docker stack | **Caddy (TLS/HTTP)** → web + api; worker; postgres; FreeRADIUS; hub-agent (host net) |
| Org create | API: DB + inventory from env (**no Docker**) |
| Routers | Inventory + hub-agent peer + `.rsc` |

## Deploy (recommended)

```bash
# --- Option A (best): passwordless SSH once ---
ssh-keygen -t ed25519 -N '' -f ~/.ssh/id_ed25519   # if you have no key yet
ssh-copy-id root@169.58.144.247                    # password once
./deploy/vps/deploy.sh root@169.58.144.247         # no password after

# --- Option B: password once via sshpass (ControlMaster) ---
# Interactive (TTY): script prompts once for password if no key.
./deploy/vps/deploy.sh root@169.58.144.247

# Non-interactive agent/CI-style (password not written to disk by us):
#   export SSHPASS='your-root-password'
#   ./deploy/vps/deploy.sh root@169.58.144.247
#   unset SSHPASS
```

Env for this Contabo box: `deploy/compose/.env` (or `cp deploy/vps/env.example deploy/compose/.env`).
Re-deploy after code changes: same command (rsync + compose up --build).

### Flags

| Flag | Meaning |
| :--- | :--- |
| `--install-wg` | Run host-init if no WireGuard interface |
| `--no-strict-wg` | Allow stack without WireGuard |

### What the scripts fix

| Issue | Fix |
| :--- | :--- |
| Multiple password prompts | SSH **ControlMaster** reuses one session for rsync/scp/ssh |
| Ubuntu needrestart menus | `DEBIAN_FRONTEND=noninteractive` + `NEEDRESTART_MODE=a` |
| Wrong WG iface name | Auto-detect `wg show interfaces` and write into `.env` |

## Firewall

| Port | Proto | Service |
| :--- | :--- | :--- |
| 80, **443** | TCP | Caddy HTTP + HTTPS (Let's Encrypt on `syntropy.com.ng`) |
| **443** | UDP | HTTP/3 |
| 1812, 1813 | UDP | FreeRADIUS |
| 51820 | UDP | WireGuard hub |
| 8090 | TCP | hub-agent — **not public** (deploy DROPs it on INPUT) |

Deploy opens the public ports on the **host** (iptables). You must **also** open 80/443 TCP in **Contabo Cloud Firewall** — ACME HTTP-01 needs **80**.

Captive portal for new bootstraps is **https://syntropy.com.ng/p/{slug}**. Existing routers that still walled-garden the VPS IPv4 keep working on `http://169.58.144.247`.

## This VPS

| Field | Value |
| :--- | :--- |
| Host | `root@169.58.144.247` |
| Hub address | `10.0.0.1/24` |
| Listen | `51820` |
| Public key | Live: `wg show wg-syntropy public-key` (deploy auto-syncs; was UU9L7k… on last check) |
| App | https://syntropy.com.ng/ |
| Portal (captive) | https://syntropy.com.ng/p/{slug} (IP HTTP fallback still served) |

## Env templates

- **Local ready file:** [`deploy/compose/.env`](../compose/.env) (gitignored)
- **Canonical comments:** [`deploy/compose/.env.example`](../compose/.env.example)
- **VPS sketch:** [`env.example`](./env.example)

## Local full stack (laptop)

```bash
cp deploy/compose/.env.example deploy/compose/.env
# for pure local, set PUBLIC_* back to localhost if needed
docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d --build
```
