# Syntropy Radius (FreeRADIUS)

Phase 0.5 / 1 lab configuration.

## Schema

Application migrations create FreeRADIUS SQL tables (`nas`, `radcheck`, `radreply`, `radacct`) in the same Postgres database as Syntropy Core.

## Lab notes

| Item | Value |
| :--- | :--- |
| Auth | UDP 1812 |
| Acct | UDP 1813 |
| Clients | Prefer `nas.shortname` = `routers.nas_identifier`; secret dual-stored at bootstrap |
| Users | `e_<uuid>` Cleartext-Password in `radcheck` |

## Docker (optional)

```bash
# Example: freeradius with SQL (operator-tuned). Official image requires custom mods.
# For Phase 1 CI we verify SQL rows via worker + optional radtest in lab.
docker run --rm -p 1812:1812/udp -p 1813:1813/udp freeradius/freeradius-server:latest
```

Production deploy should use `clients.conf` catch-all **or** SQL `nas` table with `require_message_authenticator` per policy.

Do not commit live secrets.
