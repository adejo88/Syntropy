#!/bin/sh
# Regression: the entrypoint used to uncomment
#   # simul_count_query     - query for the number of current connections
# which FreeRADIUS parses as a section and dies with
#   Expecting section start brace '{' after "simul_count_query -"
set -eu
cd "$(dirname "$0")"
PATCH="./patch-sql-queries.sh"
fail() { echo "FAIL: $*" >&2; exit 1; }

assert_sane() {
  f=$1
  if grep -Eq '^[[:space:]]*simul_count_query[[:space:]]+-' "$f"; then
    fail "$2: uncommented doc line 'simul_count_query -' (FreeRADIUS will not start)"
  fi
  if ! grep -Eq '^[[:space:]]*simul_count_query[[:space:]]*=' "$f"; then
    fail "$2: missing simul_count_query = assignment (Simultaneous-Use disabled)"
  fi
  if ! grep -q "callingstationid <> '%{Calling-Station-Id}'" "$f"; then
    fail "$2: simul_count_query must exclude current Calling-Station-Id"
  fi
  # HP-06: stale sessions must not count (roaming lockout fix)
  if ! grep -q "COALESCE(acctupdatetime, acctstarttime) > NOW() - INTERVAL" "$f"; then
    fail "$2: simul_count_query must count only recently-updated (live) sessions"
  fi
}

[ -x "$PATCH" ] || fail "patch-sql-queries.sh missing or not executable"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# --- v3.2 stock: doc comments + live assignment (current docker image) ---
cat > "$tmp/v32.conf" <<'EOF'
#######################################################################
# Simultaneous Use Checking Queries
#######################################################################
# simul_count_query     - query for the number of current connections
#                       - If this is not defined, no simultaneous use checking
#                       - will be performed by this module instance
# simul_verify_query    - query to return details of current connections for verification
#######################################################################

simul_count_query = "\
	SELECT COUNT(*) \
	FROM ${acct_table1} \
	WHERE UserName='%{SQL-User-Name}' \
	AND AcctStopTime IS NULL"
EOF
"$PATCH" "$tmp/v32.conf"
assert_sane "$tmp/v32.conf" "v3.2 stock"
grep -q '^# simul_count_query     - query' "$tmp/v32.conf" \
  || fail "v3.2 stock: documentation comment must stay commented"

# --- older stock: doc comments + commented assignment ---
cat > "$tmp/old.conf" <<'EOF'
# simul_count_query     - query for the number of current connections
#                       - If this is not defined, no simultaneous use checking
#
# Uncomment simul_count_query to enable simultaneous use checking
#
#simul_count_query = "\
#	SELECT COUNT(*) \
#	FROM ${acct_table1} \
#	WHERE UserName='%{SQL-User-Name}' \
#	AND AcctStopTime IS NULL"
EOF
"$PATCH" "$tmp/old.conf"
assert_sane "$tmp/old.conf" "older stock"
grep -q '^# simul_count_query     - query' "$tmp/old.conf" \
  || fail "older stock: documentation comment must stay commented"

# --- already-corrupt file from the previous entrypoint sed (VPS today) ---
cat > "$tmp/corrupt.conf" <<'EOF'
simul_count_query     - query for the number of current connections
#                       - If this is not defined, no simultaneous use checking
simul_count_query = "\
	SELECT COUNT(*) \
	FROM ${acct_table1} \
	WHERE UserName='%{SQL-User-Name}' \
	AND AcctStopTime IS NULL"
EOF
"$PATCH" "$tmp/corrupt.conf"
assert_sane "$tmp/corrupt.conf" "already-corrupt"
grep -Eq '^[[:space:]]*#[[:space:]]*simul_count_query[[:space:]]+-' "$tmp/corrupt.conf" \
  || fail "already-corrupt: broken doc line must be re-commented"

# --- symlink: patch must write through, not replace the link ---
mkdir -p "$tmp/real"
cp "$tmp/v32.conf" "$tmp/real/queries.conf"
ln -s "$tmp/real/queries.conf" "$tmp/link.conf"
"$PATCH" "$tmp/link.conf"
[ -L "$tmp/link.conf" ] || fail "symlink was replaced by a regular file"
assert_sane "$tmp/real/queries.conf" "symlink target"

# Image pin: :latest crash-looped production (v4 raddb + doc-comment sed).
grep -q 'FROM freeradius/freeradius-server:3.2' Dockerfile \
  || fail "Dockerfile must pin FreeRADIUS 3.2.x, not :latest"
grep -q 'freeradius-server:latest' Dockerfile \
  && fail "Dockerfile must not use :latest"

echo "ok patch-sql-queries"
