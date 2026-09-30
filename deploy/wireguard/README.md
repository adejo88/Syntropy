# Host-native WireGuard hub

WireGuard runs on the **VPS kernel**. FreeRADIUS and hub-agent run in Docker. Org signup does **not** install WireGuard.

## Already installed (typical Contabo)

If `wg show wg-syntropy` (or your interface) already works:

1. Export the hub **public** key into `deploy/compose/.env` as `SYNTROPY_WG_HUB_PUBLIC_KEY`.
2. Set `SYNTROPY_PUBLIC_HOST` and `SYNTROPY_WG_HUB_ENDPOINT=HOST:51820`.
3. Deploy platform: `./deploy/vps/deploy.sh user@vps` (verifies WG; does not reinstall).

```bash
# Show public key if you used host-init paths:
cat /etc/syntropy/wg/hub.pub
# or parse from conf
sudo wg show wg-syntropy public-key
```

## Fresh install

`./deploy/vps/deploy.sh user@vps` installs WireGuard when the hub interface is missing. Manual:

```bash
sudo bash deploy/wireguard/host-init.sh
```

## Files (host-init)

| Path | Purpose |
| :--- | :--- |
| `/etc/syntropy/wg/hub.key` | Hub private key (never in browser / `.rsc`) |
| `/etc/syntropy/wg/hub.pub` | Hub public key → env + org inventory |
| `/etc/wireguard/wg-syntropy.conf` | Interface |

## hub-agent

Compose runs hub-agent with `network_mode: host` and `wireguard-tools` so it can run `wg set` on the host interface when `SYNTROPY_WG_APPLY_HOST=1`. It must listen on `0.0.0.0:8090` (not loopback-only) so Core/worker can reach it via `http://host.docker.internal:8090`. Keep TCP 8090 closed on the public firewall.

## Dockerized WireGuard Migration (linuxserver/wireguard)

For containerizing WireGuard using the official `linuxserver/wireguard` Docker image while maintaining zero downtime, preserving dynamic peer management, and avoiding router fleet disruption, see the comprehensive migration guide:
- **[Docker WireGuard Migration Guide](../../docs/ops/2026-09-07-docker-wireguard-migration-guide.md)**

