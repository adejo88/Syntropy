#!/bin/sh
# Syntropy Radius — prepare FreeRADIUS SQL config, then exec freeradius.
# Default path: UDP auth/acct (VPS / Compose). Optional TCP via SYNTROPY_RADIUS_ENABLE_TCP=1.
set -eu

SQL_CONF="/etc/raddb/mods-available/sql"
TCP_SITE="/etc/raddb/sites-enabled/syntropy-tcp"

# --- resolve DB settings (env or DATABASE_URL / SYNTROPY_DATABASE_URL) ---
DB_HOST="${SYNTROPY_RADIUS_DB_HOST:-}"
DB_PORT="${SYNTROPY_RADIUS_DB_PORT:-5432}"
DB_NAME="${SYNTROPY_RADIUS_DB_NAME:-}"
DB_USER="${SYNTROPY_RADIUS_DB_USER:-}"
DB_PASS="${SYNTROPY_RADIUS_DB_PASSWORD:-}"

parse_database_url() {
  # postgres://user:pass@host:port/db?sslmode=...
  _url="$1"
  _url="${_url#postgres://}"
  _url="${_url#postgresql://}"
  DB_USER="${_url%%:*}"
  _rest="${_url#*:}"
  DB_PASS="${_rest%%@*}"
  _rest="${_rest#*@}"
  _hostport="${_rest%%/*}"
  DB_NAME="${_rest#*/}"
  DB_NAME="${DB_NAME%%\?*}"
  case "$_hostport" in
    *:*)
      DB_HOST="${_hostport%%:*}"
      DB_PORT="${_hostport#*:}"
      ;;
    *)
      DB_HOST="$_hostport"
      DB_PORT="5432"
      ;;
  esac
}

if [ -z "$DB_HOST" ] || [ -z "$DB_USER" ] || [ -z "$DB_NAME" ]; then
  _dsn="${SYNTROPY_DATABASE_URL:-${DATABASE_URL:-}}"
  if [ -n "$_dsn" ]; then
    parse_database_url "$_dsn"
  fi
fi

DB_HOST="${DB_HOST:-postgres}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-syntropy}"
DB_USER="${DB_USER:-syntropy_radius}"
if [ -z "${DB_PASS}" ]; then
  echo "FATAL: syntropy-radius missing database password (SYNTROPY_RADIUS_DB_PASSWORD)." >&2
  exit 1
fi

# Escape sed replacement specials in password
escape_sed() {
  printf '%s' "$1" | sed -e 's/[\\/&|]/\\&/g'
}

DB_HOST_ESC="$(escape_sed "$DB_HOST")"
DB_PORT_ESC="$(escape_sed "$DB_PORT")"
DB_NAME_ESC="$(escape_sed "$DB_NAME")"
DB_USER_ESC="$(escape_sed "$DB_USER")"
DB_PASS_ESC="$(escape_sed "$DB_PASS")"

if [ -w "$SQL_CONF" ] || [ -w "$(dirname "$SQL_CONF")" ]; then
  if sed -i \
    -e "s|@DB_HOST@|${DB_HOST_ESC}|g" \
    -e "s|@DB_PORT@|${DB_PORT_ESC}|g" \
    -e "s|@DB_NAME@|${DB_NAME_ESC}|g" \
    -e "s|@DB_USER@|${DB_USER_ESC}|g" \
    -e "s|@DB_PASS@|${DB_PASS_ESC}|g" \
    "$SQL_CONF" 2>/dev/null; then
    :
  else
    tmp="$(mktemp)"
    sed \
      -e "s|@DB_HOST@|${DB_HOST_ESC}|g" \
      -e "s|@DB_PORT@|${DB_PORT_ESC}|g" \
      -e "s|@DB_NAME@|${DB_NAME_ESC}|g" \
      -e "s|@DB_USER@|${DB_USER_ESC}|g" \
      -e "s|@DB_PASS@|${DB_PASS_ESC}|g" \
      "$SQL_CONF" > "$tmp"
    cat "$tmp" > "$SQL_CONF" 2>/dev/null || {
      echo "syntropy-radius: cannot rewrite $SQL_CONF; using baked defaults if any" >&2
    }
    rm -f "$tmp"
  fi
fi

# Optional TCP listeners (lab only; production VPS uses UDP 1812/1813).
ENABLE_TCP="${SYNTROPY_RADIUS_ENABLE_TCP:-0}"
if [ "$ENABLE_TCP" = "1" ]; then
  cat > "$TCP_SITE" <<'EOF'
# Syntropy — optional TCP RADIUS (set SYNTROPY_RADIUS_ENABLE_TCP=1)
listen {
	type = auth
	ipaddr = *
	port = 1812
	proto = tcp
}

listen {
	type = acct
	ipaddr = *
	port = 1813
	proto = tcp
}
EOF
  echo "syntropy-radius: TCP listeners enabled on 1812/1813" >&2
else
  rm -f "$TCP_SITE"
fi

# --- sites-enabled/default surgery -----------------------------------------
# Upstream layout changes must never silently disable SQL authorization:
# without `sql` in authorize, every Access-Request rejects (radcheck is never
# consulted) and hotspot users bounce back to the captive portal forever.
DEFAULT_SITE="/etc/raddb/sites-enabled/default"

authorize_section() {
  # Top-level sections close with "}" at column 0 in stock FreeRADIUS site files.
  sed -n '/^[[:space:]]*authorize[[:space:]]*{$/,/^}/p' "$DEFAULT_SITE" 2>/dev/null
}

has_module_call() {
  authorize_section | grep -Eq "^[[:space:]]*-?${1}[[:space:]]*(#.*)?$"
}

# Write through a path that may be a symlink. mv would replace the link and
# leave FreeRADIUS reading the untouched target (seen as /etc/freeradius/...).
write_in_place() {
  src=$1
  dest=$2
  cat "$src" > "$dest"
  rm -f "$src"
}

insert_into_authorize() {
  tmp="$(mktemp)"
  awk -v line="$1" '
    { print }
    !done && /^[[:space:]]*authorize[[:space:]]*\{$/ { print line; done=1 }
  ' "$DEFAULT_SITE" > "$tmp"
  write_in_place "$tmp" "$DEFAULT_SITE"
}

if [ -f "$DEFAULT_SITE" ] && [ -w "$DEFAULT_SITE" ]; then
  # expiration before sql so final execution order inside authorize is sql → expiration
  for mod in expiration sql; do
    if ! has_module_call "$mod"; then
      insert_into_authorize "	-$mod"
      echo "syntropy-radius: injected -$mod into authorize{} ($DEFAULT_SITE)" >&2
    fi
  done

  # Simultaneous-Use in radcheck is a no-op unless session { sql } is live.
  if grep -q '^session {' "$DEFAULT_SITE"; then
    awk '
      BEGIN { in_s=0 }
      /^session \{/ { in_s=1; print; next }
      in_s && /^}/ {
        if (!saw) print "\tsql"
        in_s=0
      }
      in_s && $0 ~ /^[ \t]*sql/ { saw=1 }
      { print }
    ' "$DEFAULT_SITE" > "${DEFAULT_SITE}.syn"
    write_in_place "${DEFAULT_SITE}.syn" "$DEFAULT_SITE"
  else
    printf '\nsession {\n\tsql\n}\n' >> "$DEFAULT_SITE"
  fi
  echo "syntropy-radius: session { sql } enabled for Simultaneous-Use" >&2

  # Fail loud: broken AAA config = every user bounced back to the portal.
  if ! has_module_call sql || ! has_module_call expiration; then
    echo "FATAL: syntropy-radius could not enable sql/expiration in ${DEFAULT_SITE} authorize section." >&2
    echo "Refusing to start — RADIUS would reject all users. Fix the site config or image layout." >&2
    exit 1
  fi
else
  echo "FATAL: ${DEFAULT_SITE} missing or not writable; refusing to start without verified SQL authorization." >&2
  exit 1
fi

echo "syntropy-radius: sql host=${DB_HOST} port=${DB_PORT} db=${DB_NAME} user=${DB_USER}" >&2

# Localhost radtest client — never testing123. Skip if secret unset (SQL nas only).
CLIENTS_CONF="/etc/raddb/clients.conf"
RADIUS_SECRET="${SYNTROPY_RADIUS_SECRET:-}"
if [ -f "$CLIENTS_CONF" ] && [ -w "$CLIENTS_CONF" ]; then
  if [ -n "$RADIUS_SECRET" ]; then
    RADIUS_SECRET_ESC="$(escape_sed "$RADIUS_SECRET")"
    sed -i -e "s|@RADIUS_SECRET@|${RADIUS_SECRET_ESC}|g" "$CLIENTS_CONF"
  else
    echo "syntropy-radius: SYNTROPY_RADIUS_SECRET unset — disabling static localhost client (SQL nas only)" >&2
    printf '# no static clients; SQL nas table is authoritative\n' > "$CLIENTS_CONF"
  fi
fi

# Patch each queries.conf once (raddb and /etc/freeradius may be the same inode).
QUERIES_SEEN=" "
patch_queries() {
  q=$1
  [ -f "$q" ] && [ -w "$q" ] || return 0
  id=$(ls -i "$q" 2>/dev/null | awk '{print $1}')
  [ -n "$id" ] || id=$q
  case "$QUERIES_SEEN" in
    *" $id "*) return 0 ;;
  esac
  QUERIES_SEEN="$QUERIES_SEEN$id "

  # AAA-02: the old redaction here sed-matched a flat User-Password default
  # translation, which never matched the nested one 3.2.8 ships, and logged
  # success anyway. patch-sql-queries.sh now deletes the upstream post-auth
  # section and mods-available/sql owns a password-free statement; fail loud if
  # a credential-writing one is still reachable, because that is silent
  # cleartext storage of every voucher code.
  /usr/local/bin/patch-sql-queries.sh "$q"
  # Column-0: accounting{} has an indented post-auth subsection for radacct that
  # must not trip this guard.
  if grep -Eq '^post-auth[[:space:]]*[{]' "$q"; then
    echo "FATAL: syntropy-radius could not remove the upstream post-auth section from $q." >&2
    echo "It writes User-Password/Chap-Password into radpostauth.pass, i.e. cleartext" >&2
    echo "credentials for every login AND every failed attempt. Refusing to start." >&2
    exit 1
  fi
  if grep -qF -e "'%{User-Password}'" -e "'%{%{User-Password}" "$q"; then
    echo "FATAL: syntropy-radius found a password translation left in $q; radpostauth would store cleartext." >&2
    exit 1
  fi
  if grep -q 'Acct-Input-Gigawords' "$q" && grep -q 'Acct-Output-Gigawords' "$q"; then
    echo "syntropy-radius: accounting folds Acct-*-Gigawords into 64-bit octets ($q)" >&2
  else
    echo "syntropy-radius: WARNING $q missing Acct-*-Gigawords fold — 4GiB wrap risk" >&2
  fi
  echo "syntropy-radius: simul_count_query enabled, post-auth statement owned by repo config ($q)" >&2
}

patch_queries /etc/raddb/mods-config/sql/main/postgresql/queries.conf
patch_queries /etc/freeradius/3.0/mods-config/sql/main/postgresql/queries.conf
patch_queries /etc/freeradius/mods-config/sql/main/postgresql/queries.conf

# A queries.conf we could not even patch would keep upstream's cleartext
# radpostauth insert, so treat that as fatal too.
for q in /etc/raddb/mods-config/sql/main/postgresql/queries.conf \
         /etc/freeradius/3.0/mods-config/sql/main/postgresql/queries.conf \
         /etc/freeradius/mods-config/sql/main/postgresql/queries.conf; do
  [ -f "$q" ] || continue
  if [ ! -w "$q" ] && grep -Eq '^post-auth[[:space:]]*[{]' "$q"; then
    echo "FATAL: $q is read-only and still holds the upstream post-auth section." >&2
    echo "Refusing to start with a query that stores passwords in radpostauth.pass." >&2
    exit 1
  fi
done

# SYNTROPY_SITE_AUTHZ is off | shadow | enforce. Unset is off: do not call the
# function. Shadow logs and does not reject. Enforce is a later deploy; the
# shipped policy has no reject statement. The marker is where enforce inserts one.
POLICY="/etc/raddb/policy.d/syntropy-site-authz"
SITE_AUTHZ="${SYNTROPY_SITE_AUTHZ:-off}"
case "$SITE_AUTHZ" in
  off|shadow|enforce) ;;
  *)
    echo "syntropy-radius: unknown SYNTROPY_SITE_AUTHZ, using off" >&2
    SITE_AUTHZ=off
    ;;
esac
printf '%s\n' "$SITE_AUTHZ" > /tmp/syntropy-site-authz
echo "syntropy-radius: site authz ${SITE_AUTHZ}" >&2

insert_site_authz_calls() {
  need_auth=1
  need_acct=1
  need_post=1
  if authorize_section | grep -Eq '^[[:space:]]*syntropy_site_authz[[:space:]]*(#.*)?$'; then
    need_auth=0
  fi
  if sed -n '/^accounting[[:space:]]*{$/,/^}/p' "$DEFAULT_SITE" | grep -Eq '^[[:space:]]*syntropy_accounting_on[[:space:]]*(#.*)?$'; then
    need_acct=0
  fi
  if sed -n '/^post-auth[[:space:]]*{$/,/^}/p' "$DEFAULT_SITE" | grep -Eq '^[[:space:]]*syntropy_note_client_seen[[:space:]]*(#.*)?$'; then
    need_post=0
  fi
  tmp="$(mktemp)"
  awk -v need_auth="$need_auth" -v need_acct="$need_acct" -v need_post="$need_post" '
    BEGIN { sect = ""; did_auth = 0; did_acct = 0 }
    /^authorize[[:space:]]*\{$/ { sect = "authorize"; print; next }
    /^accounting[[:space:]]*\{$/ { sect = "accounting"; print; next }
    /^post-auth[[:space:]]*\{$/ {
      sect = "post-auth"
      print
      if (need_post == 1) print "\tsyntropy_note_client_seen"
      next
    }
    sect != "" && /^}$/ { sect = ""; print; next }
    sect == "authorize" && need_auth == 1 && did_auth == 0 && /^[[:space:]]*-sql[[:space:]]*(#.*)?$/ {
      print
      print "\tsyntropy_site_authz"
      did_auth = 1
      next
    }
    sect == "accounting" && need_acct == 1 && did_acct == 0 && /^[[:space:]]*-sql[[:space:]]*(#.*)?$/ {
      print
      print "\tsyntropy_accounting_on"
      did_acct = 1
      next
    }
    { print }
  ' "$DEFAULT_SITE" > "$tmp"
  write_in_place "$tmp" "$DEFAULT_SITE"
}

if [ "$SITE_AUTHZ" = "shadow" ] || [ "$SITE_AUTHZ" = "enforce" ]; then
  if [ ! -f "$POLICY" ]; then
    echo "FATAL: syntropy-radius missing ${POLICY}." >&2
    exit 1
  fi
  if [ "$SITE_AUTHZ" = "enforce" ]; then
    if ! grep -q 'syntropy-site-authz-action' "$POLICY"; then
      echo "FATAL: syntropy-site-authz-action marker missing; refusing to enforce." >&2
      exit 1
    fi
    if ! grep -Eq '^[[:space:]]*reject[[:space:]]*$' "$POLICY"; then
      tmp="$(mktemp)"
      awk '
        { print }
        index($0, "syntropy-site-authz-action") { print "\t\treject" }
      ' "$POLICY" > "$tmp"
      write_in_place "$tmp" "$POLICY"
    fi
  fi
  insert_site_authz_calls
  if ! authorize_section | grep -Eq '^[[:space:]]*syntropy_site_authz[[:space:]]*(#.*)?$'; then
    echo "FATAL: undashed syntropy_site_authz missing from authorize. A dashed call does not count." >&2
    exit 1
  fi
  if ! sed -n '/^accounting[[:space:]]*{$/,/^}/p' "$DEFAULT_SITE" | grep -Eq '^[[:space:]]*syntropy_accounting_on[[:space:]]*(#.*)?$'; then
    echo "FATAL: syntropy_accounting_on missing from accounting." >&2
    exit 1
  fi
  if ! sed -n '/^post-auth[[:space:]]*{$/,/^}/p' "$DEFAULT_SITE" | grep -Eq '^[[:space:]]*syntropy_note_client_seen[[:space:]]*(#.*)?$'; then
    echo "FATAL: syntropy_note_client_seen missing from post-auth." >&2
    exit 1
  fi
  # The call belongs at the top of post-auth, not inside Post-Auth-Type REJECT.
  if ! awk '
    /^post-auth[[:space:]]*\{$/ { in_post = 1; next }
    in_post && /^[[:space:]]*Post-Auth-Type[[:space:]]+REJECT[[:space:]]*\{/ { exit 1 }
    in_post && /^[[:space:]]*syntropy_note_client_seen[[:space:]]*(#.*)?$/ { found = 1; exit 0 }
    in_post && /^}$/ { exit 1 }
    END { if (!found) exit 1 }
  ' "$DEFAULT_SITE"; then
    echo "FATAL: syntropy_note_client_seen must run in post-auth before Post-Auth-Type REJECT." >&2
    exit 1
  fi
fi

if [ -n "$RADIUS_SECRET" ]; then
  if ! grep -q 'shortname = syntropy-cgnat' "$CLIENTS_CONF"; then
    echo "FATAL: client syntropy-cgnat missing from ${CLIENTS_CONF}." >&2
    exit 1
  fi
  echo "syntropy-radius: client syntropy-cgnat loaded" >&2
  if ! grep -q 'client dynamic_tunnel' "$CLIENTS_CONF"; then
    echo "FATAL: client dynamic_tunnel missing from ${CLIENTS_CONF}." >&2
    exit 1
  fi
  # 10.0.0.0/24 beside the static catch-all is the rollout. A dynamic
  # 0.0.0.0/0 never runs while syntropy-cgnat exists, so refuse that pair.
  if ! awk '
    /^client[[:space:]]/ { in_c = 1; ip = 0; dyn = 0; next }
    in_c && /^}/ {
      if (ip && dyn) bad = 1
      in_c = 0
      next
    }
    in_c && /ipaddr[[:space:]]*=[[:space:]]*0\.0\.0\.0\/0/ { ip = 1 }
    in_c && /dynamic_clients[[:space:]]*=/ { dyn = 1 }
    END { exit bad ? 1 : 0 }
  ' "$CLIENTS_CONF"; then
    echo "FATAL: a dynamic 0.0.0.0/0 client cannot sit beside syntropy-cgnat." >&2
    exit 1
  fi
fi

for dyn in /etc/raddb/sites-available/dynamic_clients /etc/raddb/sites-enabled/dynamic_clients; do
  if [ ! -e "$dyn" ]; then
    echo "FATAL: missing virtual server ${dyn}." >&2
    exit 1
  fi
  if grep -q 'testing123' "$dyn"; then
    echo "FATAL: ${dyn} contains testing123." >&2
    exit 1
  fi
done
echo "syntropy-radius: dynamic_clients virtual server enabled" >&2

# Official 3.2 image user is freerad; /etc/raddb → /etc/freeradius.
# freeradius -XC runs after the patches and the chown, before exec.
# A missing virtual server fails the check. Do not print the success log.
if [ "$(id -u)" = "0" ] && command -v gosu >/dev/null 2>&1 && id freerad >/dev/null 2>&1; then
  chown -R freerad:freerad /etc/freeradius
  run_as_freerad() { gosu freerad "$@"; }
else
  run_as_freerad() { "$@"; }
fi

xc_log="$(mktemp)"
set +e
run_as_freerad freeradius -XC >"$xc_log" 2>&1
xc_rc=$?
set -e
if [ "$xc_rc" -ne 0 ]; then
  filtered="$(mktemp)"
  cp "$xc_log" "$filtered"
  if [ -n "$DB_PASS" ]; then
    grep -F -v -e "$DB_PASS" "$filtered" > "${filtered}.next" || true
    mv "${filtered}.next" "$filtered"
  fi
  if [ -n "$RADIUS_SECRET" ]; then
    grep -F -v -e "$RADIUS_SECRET" "$filtered" > "${filtered}.next" || true
    mv "${filtered}.next" "$filtered"
  fi
  grep -E -v -i 'password|secret' "$filtered" >&2 || true
  rm -f "$filtered" "$xc_log"
  echo "FATAL: freeradius -XC failed. Refusing to start." >&2
  exit 1
fi
rm -f "$xc_log"
echo "syntropy-radius: freeradius -XC ok" >&2

if [ "$(id -u)" = "0" ] && command -v gosu >/dev/null 2>&1 && id freerad >/dev/null 2>&1; then
  exec gosu freerad "$@"
fi
exec "$@"
