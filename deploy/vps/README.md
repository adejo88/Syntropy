# Single-VPS deploy (Contabo)

## Fresh wipe

One command from your laptop after the VPS is a clean Ubuntu and you can SSH as root:

```bash
# DNS first: A syntropy.com.ng + www → VPS IPv4
# Contabo Cloud Firewall: allow TCP 22/80/443, UDP 443/1812/1813/51820

ssh-copy-id root@YOUR_VPS_IP          # once
./deploy/vps/deploy.sh root@YOUR_VPS_IP
```

That install:

| Step | What |
| :--- | :--- |
| Secrets | Creates `deploy/compose/.env` from `env.example` and fills every `CHANGE_ME` (JWT, KMS, hub token, Postgres, RADIUS) |
| Host | `rsync`, curl, iptables-persistent, WireGuard, unattended-upgrades, timezone `Africa/Lagos` |
| Docker | Engine + compose plugin |
| WireGuard | New hub keypair at `/etc/syntropy/wg`, interface `wg-syntropy` `10.0.0.1/24` `:51820` |
| Firewall | ACCEPT 22/80/443 TCP and 443/51820/1812/1813 UDP; DROP public 8090; persist rules |
| Stack | Caddy, API, worker, Postgres, FreeRADIUS, hub-agent |
| Backup | cron `0 3 * * *` → `/var/backups/syntropy/*.sql.gz` |

Keep `deploy/compose/.env` (mode 600) off the VPS as well — it is gitignored. Re-running deploy does **not** rotate secrets that already look real.

To force new secrets (new empty database): delete `deploy/compose/.env` locally, then deploy again.

## Re-deploy (code only)

```bash
./deploy/vps/deploy.sh root@YOUR_VPS_IP
```

Same command. Existing WireGuard keys and `.env` secrets stay.

### Flags

| Flag | Meaning |
| :--- | :--- |
| *(default)* | Install missing Docker + WireGuard + persist firewall |
| `--no-install-wg` | Do not run host-init if the hub interface is missing |
| `--no-strict-wg` | Allow the stack to start without WireGuard (lab only) |

### Auth

| Mode | How |
| :--- | :--- |
| Key (best) | `ssh-copy-id root@HOST` then deploy |
| Password once | Script prompts; ControlMaster reuses the session |
| CI | `export SSHPASS='…'` (needs `sshpass`) |

## Architecture

| Layer | Lifecycle |
| :--- | :--- |
| Host WireGuard | Installed by deploy on first run |
| Docker stack | Caddy (TLS) → web + api; worker; postgres; FreeRADIUS; hub-agent (host net) |
| Org create | API: DB + inventory from env (no extra Docker) |

## Firewall

| Port | Proto | Service |
| :--- | :--- | :--- |
| 22 | TCP | SSH (deploy always ACCEPTs this) |
| 80, **443** | TCP | Caddy HTTP + HTTPS (Let's Encrypt) |
| **443** | UDP | HTTP/3 |
| 1812, 1813 | UDP | FreeRADIUS |
| 51820 | UDP | WireGuard hub |
| 8090 | TCP | hub-agent — **not public** (DROP persisted) |
| 5050 | TCP | pgAdmin (`docker compose --profile ops up -d`) via SSH tunnel |

Also open 80/443 TCP in **Contabo Cloud Firewall** — ACME HTTP-01 needs **80**.

## This VPS (current)

| Field | Value |
| :--- | :--- |
| Host | `root@169.58.144.247` |
| Hub address | `10.0.0.1/24` |
| Listen | `51820` |
| Public key | Live: `wg show wg-syntropy public-key` (deploy writes it into `.env`) |
| App | https://syntropy.com.ng/ |
| Portal | https://syntropy.com.ng/p/{slug} |

## Env

- Generated on first deploy: [`deploy/compose/.env`](../compose/.env) (gitignored)
- Comments: [`deploy/compose/.env.example`](../compose/.env.example)
- Template: [`env.example`](./env.example)

Public hosts refuse placeholder JWT / KMS / hub tokens. `provision-env.sh` generates those before compose starts. **Missing keys** (for example a newly required `POSTGRES_RADIUS_PASSWORD` on an existing `.env`) are filled; already-real secrets are never rotated.

## Backups

Daily on the VPS: `/var/backups/syntropy/syntropy-*.sql.gz` (14-day retention). Copy off-box. Manual:

```bash
ssh root@HOST 'BACKUP_DIR=/var/backups/syntropy /opt/syntropy/deploy/compose/backup.sh'
```

## Local laptop stack

```bash
cp deploy/compose/.env.example deploy/compose/.env
docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d --build
```
