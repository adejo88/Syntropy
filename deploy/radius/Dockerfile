# Syntropy Radius — FreeRADIUS SQL (PostgreSQL) lab image
FROM freeradius/freeradius-server:latest

USER root

COPY raddb/clients.conf /etc/raddb/clients.conf
COPY raddb/mods-available/sql /etc/raddb/mods-available/sql
COPY docker-entrypoint.sh /usr/local/bin/syntropy-radius-entrypoint.sh

RUN chmod +x /usr/local/bin/syntropy-radius-entrypoint.sh \
	&& ln -sfr /etc/raddb/mods-available/sql /etc/raddb/mods-enabled/sql \
	&& rm -f /etc/raddb/sites-enabled/inner-tunnel \
	&& sed -i \
		-e 's/^\t#\s*-sql$/\t-sql/' \
		-e 's/^\t#\s*sql$/\tsql/' \
		/etc/raddb/sites-enabled/default \
	|| true

ENTRYPOINT ["/usr/local/bin/syntropy-radius-entrypoint.sh"]
CMD ["freeradius", "-f", "-l", "stdout"]
