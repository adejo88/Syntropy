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
| 80, **443** | TCP | Caddy HTTP + HTTPS (`tls internal` self-signed on bare IP) |
| 1812, 1813 | UDP | FreeRADIUS |
| 51820 | UDP | WireGuard hub |

Deploy opens these on the **host** (iptables/ufw). You must **also** open them in **Contabo Cloud Firewall**.  
If `curl -k https://127.0.0.1/healthz` works on the VPS but `https://PUBLIC_IP` fails, Contabo’s panel is still blocking 443.

Captive portal uses **http://IP/p/{slug}** (phones often reject self-signed HTTPS).

## This VPS

| Field | Value |
| :--- | :--- |
| Host | `root@169.58.144.247` |
| Hub address | `10.0.0.1/24` |
| Listen | `51820` |
| Public key | Live: `wg show wg-syntropy public-key` (deploy auto-syncs; was UU9L7k… on last check) |
| App | https://169.58.144.247/ (self-signed) and http://169.58.144.247/ |
| Portal (captive) | http://169.58.144.247/p/{slug} |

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
