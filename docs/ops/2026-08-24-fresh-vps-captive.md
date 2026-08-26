# Fresh VPS — captive last-mile (2026-08-24 audit)

Money handling is healthy. Internet after pay/voucher needs this last mile on a **new** VPS plus a **re-imported** router bootstrap.

## 1. VPS

```bash
# DNS A syntropy.com.ng + www → new VPS
# Contabo Cloud Firewall: TCP 80/443, UDP 443/1812/1813/51820

./deploy/vps/deploy.sh root@NEW_VPS_IP
```

Keep `deploy/compose/.env` if existing routers must keep the same `SYNTROPY_RADIUS_SECRET`. A new secret means every NAS must re-bootstrap.

Expect deploy log: `API healthy`, `FreeRADIUS ready`. Then:

```bash
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Image}}'
docker logs syntropy-radius 2>&1 | grep -E 'Ready to process|unknown client|Errors reading'
ss -ulnp | grep 1812
```

Images: `syntropy/core`, `syntropy/web`, `syntropy/edge`, `syntropy/radius` (`:production`). Radius is `freeradius/freeradius-server:3.2.8`.

## 2. Router (required — HTML lives on the NAS)

Re-import **v8.5** bootstrap (`rotate` only if WG keys must change). Then:

```text
/system identity print
/radius print
/ip hotspot profile print
/ip hotspot walled-garden print
/tool fetch url="https://syntropy.com.ng/hotspot/main/login.html" dst-path=hotspot/login.html check-certificate=no
/tool fetch url="https://syntropy.com.ng/hotspot/main/connect.html" dst-path=hotspot/connect.html check-certificate=no
/tool fetch url="https://syntropy.com.ng/hotspot/main/alogin.html" dst-path=hotspot/alogin.html check-certificate=no
/tool fetch url="https://syntropy.com.ng/hotspot/main/error.html" dst-path=hotspot/error.html check-certificate=no
/ip hotspot user profile set [find name=syntropy-1dev] keepalive-timeout=none status-autorefresh=none
```

`login-by` must be `http-pap,cookie,mac-cookie` (no `http-chap`). Identity must equal `routers.nas_identifier`. `/radius add` must **not** contain `nas-id=`.

## 3. SQL sanity

```sql
SELECT nasname, shortname FROM nas;
SELECT status, count(*) FROM entitlements GROUP BY 1;
SELECT username, attribute FROM radcheck WHERE attribute = 'Cleartext-Password' LIMIT 5;
```

`nas` should have `0.0.0.0/0` / `syntropy-cgnat` after API boot (`EnsurePlatformNAS`). Packet auth uses `clients.conf` catch-all, not SQL `read_clients`.

## 4. Field test

1. Forget SSID, join **Syntropy WIFI**.
2. Splash **Get Internet Access** → Gate (not an infinite load).
3. Unused voucher or a **new** 10-minute plan (old grants expire in 10 minutes).
4. Phone leaves Gate for `http://main.wifi/connect.html`, then internet.
5. VPS: `radpostauth` **Access-Accept**; `radacct` session **> 1s**; router `/ip hotspot active print` shows the MAC.

Do not walled-garden `captive.apple.com` / `connectivitycheck.*`.
