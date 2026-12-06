# Runbook: Greenfield Syntropy on `173.212.201.114`

| Field | Value |
| :--- | :--- |
| Status | Planned |
| Plan | [`docs/superpowers/plans/2026-12-06-new-vps-wildcard-to-apex-cutover.md`](../superpowers/plans/2026-12-06-new-vps-wildcard-to-apex-cutover.md) |
| Nature | **Clean / new system** — no OpenShip import |
| New production | Single-host `173.212.201.114` |
| Launch hostnames | `app.syntropy.com.ng` / `platform.syntropy.com.ng` |
| Later apex (optional) | `syntropy.com.ng` / `www` / `admin.syntropy.com.ng` |
| Old OpenShip | `169.58.144.247` — leave alone (separate system) |

## Non-goals

- No Postgres dump/restore from OpenShip  
- No copying KMS / RADIUS / JWT / WireGuard keys from OpenShip  
- No migrating existing OpenShip tenants or routers  

## Seeded identity (only)

| Field | Value |
| :--- | :--- |
| Org | `Syntropy Platform` |
| Admin email | `adejo88@gmail.com` |
| Role | platform `superadmin` + org `owner` |
| Also seed | nothing else (no sites, routers, packages, vouchers) |
| Command | `syntropy-first-admin adejo88@gmail.com "Syntropy Platform"` |
| Creds file | `/opt/syntropy/.admin-creds` (mode 600) |

## Operator gates

- [ ] DNS: `app.syntropy.com.ng` + `platform.syntropy.com.ng` → `173.212.201.114` (override wildcard; leave apex/admin on OpenShip)
- [ ] New VPS wiped empty (`WIPE_SECRETS=1`)
- [ ] Fresh Mode A deploy + new secrets generated on host
- [ ] `first-admin` for `adejo88@gmail.com` / `Syntropy Platform` only
- [ ] SQL seed shape verified (1 org, 1 user, business tables empty)
- [ ] Mode A health / backup / restore-test proven
- [ ] (Optional) Mode B env + apex DNS when ready to put `syntropy.com.ng` on this greenfield box

## Evidence

| Item | Value |
| :--- | :--- |
| Wipe completed (WAT) | 2026-12-06 ~12:20 |
| Mode A go-live (WAT) | 2026-12-06 ~12:24 |
| Release SHA | `06351e09ca29` |
| WG hub public key (new) | `G9vfTagyxAhq+vQ8P62CnHAgQktzAxIVSkmzJ+GgaFY=` |
| Seeded admin | `adejo88@gmail.com` |
| Mode B used? | not yet |

## Rollback

- **Mode A issues:** redeploy prior release symlink; DNS for `syntropy.com` unchanged or removed.  
- **Mode B issues:** point `syntropy.com.ng` DNS back to prior target; optionally `cutover-env.sh mode-a` so `app.syntropy.com` remains canonical.
