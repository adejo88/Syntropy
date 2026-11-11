# Multitenant upgrade runbook (single-tenant prod → multitenant)

This runbook takes the live single-tenant VPS to the multitenant code (migrations
000056–000078). Follow it in order. Stop at any FAIL. The live router
`bbccb1b3-ad51-463b-a6bc-3fec691eb21b` (org `506a3ec4-…`, tunnel IP `10.0.0.2`)
must keep authenticating the whole time.

Invariants for the whole upgrade:

- `SYNTROPY_ALLOW_SIGNUP` and `SYNTROPY_PLATFORM_BILLING` stay unset or off.
- Keep the existing `SYNTROPY_KMS_MASTER_KEY_B64`. A new key makes stored router credentials unreadable.
- The live router stays frozen. Deleting, pushing to or disabling it returns `409 BOOTSTRAP_FROZEN`.
- Do not remove the `syntropy-cgnat` (`0.0.0.0/0`) nas row. The public RADIUS path depends on it.
- Never run `docker compose down -v`.

## 0. Prerequisites (laptop)

- The branch is merged and the images are built. CI must be green: Go tests, web lint/tsc/build, compose smoke.
- Docker and Go 1.2x are installed locally for the rehearsal.

## 1. Backup (on the VPS)

```bash
cd /opt/syntropy   # REMOTE_DIR
./deploy/compose/backup.sh                     # writes /var/backups/syntropy/<ts>.sql.gz
ls -lh /var/backups/syntropy | tail -3
cp deploy/compose/.env /root/syntropy.env.pre-multitenant && chmod 600 /root/syntropy.env.pre-multitenant
docker compose --env-file deploy/compose/.env -f deploy/compose/docker-compose.yml images > /root/images.pre-multitenant.txt
iptables-save > /root/iptables.pre-multitenant.rules
```

Copy the newest dump to your laptop over scp. Treat it as secret, because it contains RADIUS secrets and hashes.

## 2. Preflight on the restored dump, then on prod (read-only)

On the laptop, the rehearsal in step 3 runs the preflight against a copy of the dump.
On the VPS, the preflight only reads: it runs everything inside `BEGIN TRANSACTION READ ONLY … ROLLBACK`.

```bash
PSQL="docker compose --env-file deploy/compose/.env -f deploy/compose/docker-compose.yml exec -T postgres psql -U postgres -d syntropy" \
  ./deploy/vps/preflight-multitenant.sh deploy/compose/.env
```

The preflight must end with `0 FAIL`. It checks:

- the schema version. `55` is normal.
- `56` without `sites_org_id_id_key` means the old audit 000056 ran. This is a FAIL. To fix it, take a backup, then run `UPDATE schema_migrations SET version = 55, dirty = false;`. That is safe because 000063 re-drops the FK with `IF EXISTS`. Rehearse that fix first with `FIX_OLD_AUDIT_56=1`.
- the cross-org links that would abort 000056.
- the live router's org, status, wg IP and active org, plus the catch-all and tunnel nas rows. Secrets are compared only by md5.
- the `syntropy_worker` role and grants, and that the tables are owned by `syntropy_migrate`.
- the env keys and the signup and billing flags.

A WARN that `SYNTROPY_RADIUS_SECRET` differs from the DB catch-all needs a decision:

- The API rewrites the catch-all from env on start.
- 000069 copies the DB secret, which is the one the router uses today, into the tunnel row before the API starts. So the tunnel path keeps working.
- The public path then uses the env secret. Either make env match, or confirm what the router is configured with.

## 3. Rehearse on the real dump (laptop)

```bash
./deploy/vps/rehearse-migrations.sh ~/syntropy-prod-<ts>.sql.gz
```

The script does the following:

1. Starts a throwaway `postgres:16-alpine`.
2. Creates the roles with `pg-sync-roles.sh`.
3. Restores the dump and runs the preflight.
4. Runs every migration as `syntropy_migrate` through the API's own code path (`go run ./cmd/migrate`), then re-syncs the roles.
5. Checks the following:
   - version 65 and clean;
   - worker can execute `syntropy_coa_secret`;
   - RLS isolation, both for the live org and for a random org;
   - `syntropy_radius_client('10.0.0.2')` is not null and equals the catch-all secret;
   - `syntropy_wg_ip_taken`.
6. Deletes the container.

It must print `rehearsal PASSED`. To test the script itself without prod data, build a synthetic fixture:
`./deploy/vps/rehearsal/make-fixture.sh /tmp/f.sql.gz` (`VERSION=56` for the old-audit case).

## 4. Env additions (laptop copy of `deploy/compose/.env`)

- `POSTGRES_WORKER_USER=syntropy_worker` and `POSTGRES_WORKER_PASSWORD=<new random>`. Running `./deploy/vps/provision-env.sh deploy/compose/.env` fills only the missing or `CHANGE_ME` values and leaves the existing secrets alone.
- Keep the KMS, JWT, RADIUS and Postgres secrets unchanged.
- `SYNTROPY_ALLOW_SIGNUP` and `SYNTROPY_PLATFORM_BILLING` stay absent or false.
- Keep `SYNTROPY_CORS_ORIGINS` limited to your own app and portal origins. Refresh cookies are `SameSite=None; Secure`.

Then run `./deploy/vps/preflight-multitenant.sh deploy/compose/.env` again against the rehearsal or prod. The env section must be all PASS.

## 5. Deploy, in this order

```bash
C="docker compose --env-file deploy/compose/.env -f deploy/compose/docker-compose.yml"
$C up -d postgres
$C up -d postgres-roles        # creates/updates syntropy_worker, grants
$C up -d api                   # runs 000056..000078, then EnsurePlatformNAS
$C logs api | grep -Ei 'migrat|000069|000078|error' | tail
$C exec -T postgres psql -U postgres -d syntropy -Atc "select version, dirty from schema_migrations"   # 65|f
$C restart postgres-roles      # grants on objects created by the new migrations
$C up -d worker radius web hub-agent
```

`./deploy/vps/deploy.sh` does the same thing in one go. Use the manual order the first time so you can check each step.

**Platform admin setup:** finish it straight away. Until setup completes, the setup URL with its one-time token is printed in the API logs:

```bash
$C logs api | grep setup_url
```

### Admin console

- The platform console is the same Next.js build on `admin.syntropy.com.ng` (Caddy → `web:3000`, host routing to `/platform`). Plat is minted only for origins in `SYNTROPY_ADMIN_ORIGINS` (default `https://admin.syntropy.com.ng`). The tenant site never receives a plat token.
- To publish it on the VPS stack:
  - set `CADDY_ADMIN_SITE=admin.syntropy.com.ng`;
  - add `https://admin.syntropy.com.ng` to `SYNTROPY_CORS_ORIGINS`;
  - point DNS for that host at the VPS, then re-run deploy.
- Leave `CADDY_ADMIN_SITE` empty to keep the console off the internet.
- Sign in there after setup and check that org 506a3ec4 shows as protected: suspend, delete and export all return 409 `LIVE_ORG_PROTECTED`.
- Revoking an admin takes effect on their next request.

## 6. RADIUS forwarding switch (staged)

1. **Leave the tunnel DNAT unapplied at first.** The router keeps using the public path through the `syntropy-cgnat` catch-all. Check that a hotspot login works and that `radacct` still gets updates.
2. Check that 000069 added the tunnel client. It must return one row with `secret_matches = t`:
   ```sql
   select nasname, shortname, description,
          secret = (select secret from nas where nasname='0.0.0.0/0') as secret_matches
   from nas where nasname = '10.0.0.2';
   select syntropy_radius_client('10.0.0.2') is not null;
   ```
3. From the wireguard namespace, run `radtest` against the hub tunnel address. Use a test voucher and the platform secret, typed at the prompt and never pasted into logs:
   ```bash
   docker exec -it syntropy-os-wireguard sh -c 'apk add -q freeradius-utils; radtest <voucher> <pw> 10.0.0.1 0 "$SECRET"'
   ```
   This gives `Access-Accept` only after the DNAT is in place. Before that, step 1 is the check.
4. Apply the tunnel DNAT with `./deploy/openship/ensure-wireguard.sh`. It installs `syntropy-tunnel-radius.service`, which is destination NAT only, so the source stays 10.0.0.2. Next:
   - Point the router's RADIUS server at `10.0.0.1`.
   - Watch the radius logs: `$C logs -f radius`. Requests must come from `10.0.0.2`, match the client, and end in `Access-Accept`.
   - Run a real voucher login.
5. If any auth fails, point the router back at the public IP, which still works. Then investigate.

## 7. Post-deploy checks

- Preflight again. It must show `schema version 65`, the tunnel nas row present, and the worker coa grant PASS.
- Deleting, pushing to or disabling the live router returns `409 BOOTSTRAP_FROZEN`.
- Sign-up endpoints are refused, and there is no billing UI.
- Vouchers, sales and dashboards for org 506a3ec4 match what was there before the upgrade.

## 8. Rollback

Pick the lowest level that fixes the problem:

1. **RADIUS only:** point the router back at the public address. Then remove the tunnel DNAT:
   ```bash
   systemctl disable --now syntropy-tunnel-radius
   iptables -t nat -F SYNTROPY_TUNNEL_RADIUS
   ```
   As a last resort, run `iptables-restore < /root/iptables.pre-multitenant.rules`. That also brings back the old masquerade path.
2. **Application:** go back to the previous images listed in `/root/images.pre-multitenant.txt` and restore `/root/syntropy.env.pre-multitenant`. The old code refuses to start on schema 65, so a full rollback also needs step 3.
3. **Database:**
   - Stop api and worker.
   - Restore the step-1 dump into a fresh database. Rename it into place, or drop and recreate `syntropy` with `postgres` as owner, after one more backup.
   - Restart the old images.
   - Do not rely on the down migrations for prod data.
