#!/bin/sh
# Regression (audit AAA-01): the radius role lost SELECT on the radreply_auth
# view created by migration 000033. FreeRADIUS kept running and stayed
# "healthy" while rlm_sql rejected EVERY Access-Request. The healthcheck must
# now fail on a permission error in the authorize read set.
set -eu
cd "$(dirname "$0")"
PROBE="./aaa-grant-probe.sh"
fail() { echo "FAIL: $*" >&2; exit 1; }

[ -x "$PROBE" ] || fail "aaa-grant-probe.sh missing or not executable"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# --- the probe must cover every relation the authorize path reads -----------
sql=$("$PROBE" --print-sql)
for rel in radcheck radreply radreply_auth radusergroup radgroupcheck radgroupreply nas; do
  printf '%s' "$sql" | grep -q "FROM $rel WHERE false" \
    || fail "probe must SELECT from $rel (permission error there = total AAA outage)"
done
# WHERE false keeps the probe free of row scans while still requiring privilege.
if printf '%s\n' "$sql" | grep -v 'WHERE false' | grep -q .; then
  fail "every probe statement must be 'WHERE false' (no row scans on a hot healthcheck)"
fi

stub_ok() {
  cat > "$tmp/psql" <<'EOF'
#!/bin/sh
exit 0
EOF
  chmod +x "$tmp/psql"
}

stub_permission_denied() {
  cat > "$tmp/psql" <<'EOF'
#!/bin/sh
echo "ERROR:  permission denied for view radreply_auth" >&2
echo "42501: INSUFFICIENT PRIVILEGE" >&2
exit 3
EOF
  chmod +x "$tmp/psql"
}

stub_missing_relation() {
  cat > "$tmp/psql" <<'EOF'
#!/bin/sh
echo 'ERROR:  relation "radreply_auth" does not exist' >&2
exit 3
EOF
  chmod +x "$tmp/psql"
}

run_probe() {
  PATH="$tmp:$PATH" SYNTROPY_RADIUS_DB_HOST=postgres SYNTROPY_RADIUS_DB_NAME=syntropy \
    SYNTROPY_RADIUS_DB_USER=syntropy_radius SYNTROPY_RADIUS_DB_PASSWORD=x \
    sh "$PROBE"
}

# --- grants present: healthy -------------------------------------------------
stub_ok
run_probe || fail "probe must pass when the radius role can read the authorize path"

# --- the exact AAA-01 failure: healthy, with a named relation ----------------
stub_permission_denied
if out=$(PATH="$tmp:$PATH" SYNTROPY_RADIUS_DB_HOST=postgres SYNTROPY_RADIUS_DB_NAME=syntropy \
   SYNTROPY_RADIUS_DB_USER=syntropy_radius SYNTROPY_RADIUS_DB_PASSWORD=x \
   sh "$PROBE" 2>&1); then
  fail "probe must fail on 'permission denied for view radreply_auth'"
fi
printf '%s' "$out" | grep -q 'radreply_auth' \
  || fail "probe must name the unreadable relation, not just 'db error'"
printf '%s' "$out" | grep -q '000035' \
  || fail "probe must point at the migration that restores the grant"
printf '%s' "$out" | grep -qiE 'rejected|portal' \
  || fail "probe must say what users experience (rejected logins)"
# Never leak the password.
printf '%s' "$out" | grep -q 'DB_PASSWORD\|password=x' \
  && fail "probe must not echo credentials"

# --- missing relation is equally fatal --------------------------------------
stub_missing_relation
run_probe 2>/dev/null && fail "probe must fail when an authorize relation does not exist"

# --- no database configured: skip, don't claim success ----------------------
out=$(PATH="$tmp:$PATH" SYNTROPY_RADIUS_DB_HOST= sh "$PROBE" 2>&1) \
  || fail "probe should skip cleanly with no database"
printf '%s' "$out" | grep -qi 'skipped' || fail "probe must say it skipped"

# --- no psql binary: warn loudly, do not report verified --------------------
mkdir -p "$tmp/nopsql"
for b in sh grep sed printf date dirname; do
  ln -s "$(command -v $b)" "$tmp/nopsql/$b" 2>/dev/null || true
done
out=$(env -i PATH="$tmp/nopsql" HOME="$tmp" SYNTROPY_RADIUS_DB_HOST=postgres SYNTROPY_RADIUS_DB_NAME=syntropy \
  sh "$PROBE" 2>&1) || true
printf '%s' "$out" | grep -qi 'unverified\|cannot run' \
  || fail "without psql the probe must warn that grants are unverified"

# --- accounting write grants are health-gated with zero-row statements -------
write_sql=$("$PROBE" --print-write-sql)
printf '%s' "$write_sql" | grep -q '^BEGIN;$' || fail "write probe must start a transaction"
printf '%s' "$write_sql" | grep -q 'INSERT INTO radacct' || fail "write probe must prove radacct INSERT"
printf '%s' "$write_sql" | grep -q 'UPDATE radacct' || fail "write probe must prove radacct UPDATE"
printf '%s' "$write_sql" | grep -q 'INSERT INTO radpostauth' || fail "write probe must prove radpostauth INSERT"
printf '%s' "$write_sql" | grep -q '^ROLLBACK;$' || fail "write probe must roll back every synthetic statement"
printf '%s' "$write_sql" | grep -q 'WHERE FALSE' || fail "write probe must use zero-row writes"
if printf '%s' "$write_sql" | grep -q 'VALUES'; then
  fail "write probe must not insert literal customer rows"
fi
if printf '%s' "$write_sql" | grep -q 'COMMIT'; then
  fail "write probe must never commit synthetic accounting"
fi

# --- healthcheck wiring: the probe must actually gate readiness -------------
grep -q 'aaa-grant-probe.sh' healthcheck.sh || fail "healthcheck must run the AAA grant probe"
grep -q 'UNHEALTHY' healthcheck.sh || fail "healthcheck must report unhealthy on probe failure"
grep -q 'postgresql-client' Dockerfile || fail "Dockerfile must install psql for the probe"
grep -q 'COPY aaa-grant-probe.sh' Dockerfile || fail "Dockerfile must ship the probe"

echo "ok aaa-grant-probe"
