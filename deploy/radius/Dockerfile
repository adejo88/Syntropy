# Syntropy Radius — FreeRADIUS 3.2 + PostgreSQL (MikroTik AAA)
# syntax=docker/dockerfile:1
#
# Pin 3.2.x. `:latest` tracks v4 and changes raddb layout; a one-line sed
# against documentation comments then crash-loops the container
# (NAS: "RADIUS server is not responding").

FROM freeradius/freeradius-server:3.2.8

LABEL org.opencontainers.image.title="Syntropy Radius" \
	org.opencontainers.image.description="FreeRADIUS 3.2 SQL (PostgreSQL) for Syntropy hotspot AAA" \
	org.opencontainers.image.vendor="Salanium Technologies" \
	org.opencontainers.image.source="https://github.com/salanium/syntropy"

USER root

# gosu: drop to freerad after rewriting raddb (official image has no gosu).
# postgresql-client: lets the healthcheck run the AAA authorize-path grant
# probe as the radius role. Without it a missing SELECT grant leaves the
# daemon "healthy" while every Access-Request is rejected (audit AAA-01).
RUN apt-get update \
	&& apt-get install -y --no-install-recommends gosu postgresql-client \
	&& rm -rf /var/lib/apt/lists/*

COPY raddb/clients.conf /etc/raddb/clients.conf
COPY raddb/mods-available/sql /etc/raddb/mods-available/sql
COPY raddb/mods-available/site_authz_would_reject /etc/raddb/mods-available/site_authz_would_reject
COPY raddb/policy.d/syntropy-site-authz /etc/raddb/policy.d/syntropy-site-authz
COPY raddb/sites-available/dynamic_clients /etc/raddb/sites-available/dynamic_clients
COPY docker-entrypoint.sh /usr/local/bin/syntropy-radius-entrypoint.sh
COPY patch-sql-queries.sh /usr/local/bin/patch-sql-queries.sh
COPY aaa-grant-probe.sh /usr/local/bin/aaa-grant-probe.sh
COPY healthcheck.sh /usr/local/bin/syntropy-radius-healthcheck.sh

RUN chmod 0755 \
		/usr/local/bin/syntropy-radius-entrypoint.sh \
		/usr/local/bin/patch-sql-queries.sh \
		/usr/local/bin/aaa-grant-probe.sh \
		/usr/local/bin/syntropy-radius-healthcheck.sh \
	&& ln -sfr /etc/raddb/mods-available/sql /etc/raddb/mods-enabled/sql \
	&& ln -sfr /etc/raddb/mods-available/site_authz_would_reject /etc/raddb/mods-enabled/site_authz_would_reject \
	&& ln -sfr /etc/raddb/mods-available/expiration /etc/raddb/mods-enabled/expiration \
	&& ln -sfr /etc/raddb/mods-available/session /etc/raddb/mods-enabled/session \
	&& ln -sfr /etc/raddb/sites-available/dynamic_clients /etc/raddb/sites-enabled/dynamic_clients \
	&& test -s /etc/raddb/sites-enabled/dynamic_clients \
	&& rm -f /etc/raddb/sites-enabled/inner-tunnel \
	&& chown -R freerad:freerad /etc/freeradius

# sites-enabled/default surgery (sql/expiration/session) happens at start so a
# future 3.2 patch cannot silently drop SQL from authorize.

EXPOSE 1812/udp 1813/udp

HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=5 \
	CMD ["/usr/local/bin/syntropy-radius-healthcheck.sh"]

ENTRYPOINT ["/usr/local/bin/syntropy-radius-entrypoint.sh"]
CMD ["freeradius", "-f", "-l", "stdout"]
