# Single-host deploy (one VPS, Docker Compose, Caddy)

Self-contained production layout for a plain Ubuntu VPS (no OpenShip). First
used for `173.212.201.114` with sslip.io hostnames.

### Hostname modes

Host lists live in `/opt/syntropy/.env` (`SYNTROPY_TENANT_HOSTS`,
`SYNTROPY_ADMIN_HOSTS`, public bases, CORS). Switch without rotating secrets:

| Mode | Command | Tenant | Admin |
|---|---|---|---|
| A (launch) | `cutover-env.sh mode-a` | `app.syntropy.com.ng` | `platform.syntropy.com.ng` |
| B (apex) | `cutover-env.sh mode-b` | `syntropy.com.ng`, `www.syntropy.com.ng` | `admin.syntropy.com.ng` |

Mode A keeps live OpenShip on apex/`admin.syntropy.com.ng`. Create explicit A
records for `app` and `platform` → this VPS (override any `*.syntropy.com.ng`
wildcard). Then `syntropy-compose up -d`. Greenfield seed:
`first-admin adejo88@gmail.com "Syntropy Platform"` only.

Helpers: `wipe-host.sh` (destructive empty), `cutover-env.sh` (Mode A/B).

## Files

| File | Purpose |
|---|---|
| `bootstrap-host.sh` | root, once: apt upgrade, unattended-upgrades, TZ, 2G swap, Docker CE (log rotation, live-restore), `deploy` user, ufw, fail2ban |
| `harden-ssh.sh` | root, once, **after** key login is proven for root + deploy: key-only SSH, `PermitRootLogin prohibit-password` |
| `docker-compose.yml` / `Caddyfile` | the stack |
| `generate-env.sh` | on the host: creates `/opt/syntropy/.env` (mode 600) and WireGuard keys; never prints secrets |
| `deploy.sh` | from a workstation: ship `git archive HEAD`, build on host, migrate, roll out, auto-rollback |
| `first-admin.sh` | first platform superadmin: operator workspace via `provision-admin`, then the FR-58 seed promotes it (creds in `/opt/syntropy/.admin-creds`) |
| `backup.sh`, `restore-test.sh`, `systemd/*` | nightly `pg_dump` (14-day retention) + restore proof |

## Topology

- Public: Caddy `80/tcp`, `443/tcp`, `443/udp` (HTTP/3); WireGuard `51820/udp`; SSH `22/tcp`.
- Postgres on `127.0.0.1:5432` only. API/web/worker are internal.
- FreeRADIUS and hub-agent share the WireGuard container's network namespace:
  routers reach RADIUS at `10.0.0.1:1812/1813` through the tunnel with their
  real `10.0.0.x` source; RADIUS has no public port. `syntropy-cgnat` client is kept.
- `SYNTROPY_TRUSTED_PROXY_CIDRS` is Caddy's pinned address (`172.30.10.10/32`) only.
- Migrations run as the one-shot `migrate` service; `postgres-roles` runs before it and `postgres-grants` after it.
- Signup off (`SYNTROPY_ALLOW_SIGNUP=0`), platform billing not passed, email off until `RESEND_API_KEY` + `SYNTROPY_EMAIL_FROM` are set.
- Company registration off until `SYNTROPY_ALLOW_REGISTRATION=1`. When on, `https://<domain>/register` takes
  applications into a review queue at `https://admin.<domain>/platform/registrations`; a superadmin approves
  (org + owner invite) or rejects. It does not open signup. Optional: `TURNSTILE_SITE_KEY` + `TURNSTILE_SECRET`,
  `SYNTROPY_PRIVACY_URL`, `SYNTROPY_TERMS_URL`, `SYNTROPY_PRIVACY_EMAIL`. See `docs/ops/company-registrations.md`.

## Host layout

```
/opt/syntropy/.env               secrets (600, deploy)
/opt/syntropy/release.env        SYNTROPY_IMAGE_TAG / SYNTROPY_REVISION of the live release
/opt/syntropy/REVISION           deployed commit sha (also image label org.opencontainers.image.revision)
/opt/syntropy/current ->         releases/<sha>
/opt/syntropy/wireguard/         hub keys + wg0.conf
/opt/syntropy/backups/           nightly dumps
/opt/syntropy/bin/syntropy-compose | syntropy-backup | syntropy-restore-test | syntropy-first-admin
```

## Fresh host

```sh
ssh root@HOST 'bash -s' < deploy/single-host/bootstrap-host.sh
# prove: ssh root@HOST true && ssh deploy@HOST true   (from every workstation)
ssh root@HOST 'bash -s' < deploy/single-host/harden-ssh.sh
SYNTROPY_BASE_DOMAIN=1-2-3-4.sslip.io make deploy-single-host HOST=deploy@1.2.3.4 ARGS=--install-units
ssh deploy@HOST /opt/syntropy/bin/syntropy-first-admin ops@example.com   # creds in /opt/syntropy/.admin-creds
```

## Redeploy / operate

```sh
make deploy-single-host HOST=deploy@173.212.201.114   # ships committed HEAD
ssh deploy@HOST /opt/syntropy/bin/syntropy-compose ps
ssh deploy@HOST /opt/syntropy/bin/syntropy-compose logs -f api
ssh deploy@HOST /opt/syntropy/bin/syntropy-backup
ssh deploy@HOST /opt/syntropy/bin/syntropy-restore-test
```

Rollback: `ln -sfn /opt/syntropy/releases/<old-sha> /opt/syntropy/current`, put
its short sha in `release.env`, `syntropy-compose up -d` (images for the last
releases stay on the host until pruned). Down migrations are never run automatically.

## Known gap: `/platform/setup` on a fresh install

The seed's one-time setup link only applies to an account that already has a
pending setup marker, but `/v1/auth/login` requires an active org membership,
so a bare platform account (no workspace) can finish setup and still cannot
sign in. `first-admin.sh` therefore creates the operator workspace first.
