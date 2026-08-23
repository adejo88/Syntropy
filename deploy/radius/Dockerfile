# Syntropy Radius — FreeRADIUS SQL (PostgreSQL)
# VPS / Compose: publish UDP 1812/1813 to the host (MikroTik AAA).
FROM freeradius/freeradius-server:latest

USER root

RUN apt-get update \
	&& apt-get install -y --no-install-recommends netcat-openbsd \
	&& rm -rf /var/lib/apt/lists/* \
	|| (apk add --no-cache netcat-openbsd 2>/dev/null || true)

COPY raddb/clients.conf /etc/raddb/clients.conf
COPY raddb/mods-available/sql /etc/raddb/mods-available/sql
COPY docker-entrypoint.sh /usr/local/bin/syntropy-radius-entrypoint.sh

RUN chmod +x /usr/local/bin/syntropy-radius-entrypoint.sh \
	&& ln -sfr /etc/raddb/mods-available/sql /etc/raddb/mods-enabled/sql \
	&& ln -sfr /etc/raddb/mods-available/expiration /etc/raddb/mods-enabled/expiration \
	&& ln -sfr /etc/raddb/mods-available/session /etc/raddb/mods-enabled/session \
	&& rm -f /etc/raddb/sites-enabled/inner-tunnel
# sites-enabled/default surgery (sql/expiration/session) happens in the
# entrypoint at start-up so upstream image layout changes cannot silently
# disable SQL authorization — the entrypoint verifies and fails loud instead.

EXPOSE 1812/udp 1813/udp

ENTRYPOINT ["/usr/local/bin/syntropy-radius-entrypoint.sh"]
CMD ["freeradius", "-f", "-l", "stdout"]
