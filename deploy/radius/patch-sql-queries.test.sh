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
  # Two missed 60 s interims plus slack: a phone whose update is late is
  # still live, a dead one stops counting well before CloseStale (4m).
  if ! grep -q "INTERVAL '150 seconds'" "$f"; then
    fail "$2: simul_count_query live window must be 150 seconds"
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


# --- Class opt-in (RFC 2866 §5.5): the 3.2.8 queries.conf `class { }`
# section ships with commented-out values; the patch must uncomment exactly
# those three items (and nothing else in the file).
cat > "$tmp/class.conf" <<'EOF'
accounting {
	reference = "%{tolower:type.%{%{Acct-Status-Type}:-%{Request-Processing-Stage}}.query}"

	column_list = "\
		AcctSessionId, \
		AcctUniqueId, \
		${..class.column_name}"

	type {
		accounting-start {
			query = "\
				INSERT INTO ${....acct_table1} \
					(AcctSessionId, AcctUniqueId, UserName, AcctStartTime, \
					 AcctInputOctets, AcctOutputOctets \
					 ${....class.column_name}) \
				VALUES ('%{Acct-Session-Id}', '%{Acct-Unique-Session-Id}', \
					'%{SQL-User-Name}', \
					%{....event_timestamp_epoch}, \
					'%{%{Acct-Input-Gigawords}:-0}'::bigint << 32, \
					'%{%{Acct-Output-Gigawords}:-0}'::bigint << 32 \
					${....class.packet_xlat})"
		}
	}
}

class {
	column_name =	# ", Class"
	packet_xlat =	# ", '%{Class}'"
	reply_xlat =	# ", '%{reply:Class}'"
}
EOF
"$PATCH" "$tmp/class.conf"
grep -Eq 'column_name[[:space:]]*=[[:space:]]*", Class"$' "$tmp/class.conf" \
  || fail "class column_name value not uncommented to \", Class\""
grep -Eq 'packet_xlat[[:space:]]*=[[:space:]]*", .%{Class}."$' "$tmp/class.conf" \
  || fail "class packet_xlat value not uncommented"
grep -Eq 'reply_xlat[[:space:]]*=[[:space:]]*", .%{reply:Class}."$' "$tmp/class.conf" \
  || fail "class reply_xlat value not uncommented"
# Upstream query text must survive untouched apart from the class opt-in.
grep -Fq '${..class.column_name}' "$tmp/class.conf" || fail "column_list lost the class hook"
grep -Fq '${....class.packet_xlat}' "$tmp/class.conf" || fail "start query lost the class hook"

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

# authorize_reply_query reads radreply_auth; a later radreply insert is left alone.
cat > "$tmp/reply.conf" <<'EOF'
authorize_reply_query = "\
	SELECT id, username, attribute, value, op \
	FROM ${authreply_table} \
	WHERE username = '%{SQL-User-Name}' \
	ORDER BY id"

simul_count_query = "SELECT COUNT(*) FROM radacct WHERE UserName='%{SQL-User-Name}' AND AcctStopTime IS NULL"
EOF
"$PATCH" "$tmp/reply.conf"
assert_sane "$tmp/reply.conf" "reply query"
grep -q 'FROM radreply_auth' "$tmp/reply.conf" \
  || fail "reply query: authorize_reply_query must read radreply_auth"
if grep -q '${authreply_table}' "$tmp/reply.conf"; then
  fail "reply query: authreply_table placeholder remains inside authorize_reply_query"
fi

grep -q 'authreply_table = "radreply_auth"' raddb/mods-available/sql \
  || fail "sql module must read radreply_auth"

# --- AAA-02: radpostauth must never receive a password ---------------------
# Verbatim v3.2.8 post-auth block. The nested '%{%{User-Password}:-%{Chap-Password}}'
# is what the old entrypoint sed silently failed to match.
cat > "$tmp/postauth.conf" <<'EOF'
class {
	column_name =	# ", Class"
	reply_xlat =	# ", '%{reply:Class}'"
}

authorize {
	query = "\
		SELECT id, username, attribute, value, op \
		FROM ${authcheck_table} \
		WHERE username = '%{SQL-User-Name}' \
		ORDER BY id"
}

accounting {
	post-auth {
		query = "\
			INSERT INTO ${....acct_table1} \
				(${...column_list}) \
			VALUES('%{Acct-Session-Id}', '%{SQL-User-Name}')"
	}

	start {
		query = "\
			UPDATE ${....acct_table1} \
			SET AcctStartTime = ${....event_timestamp} \
			WHERE AcctUniqueId = '%{Acct-Unique-Session-Id}'"
	}

	stop {
		query = "\
			UPDATE ${....acct_table2} \
			SET AcctStopTime = ${....event_timestamp} \
			WHERE AcctUniqueId = '%{Acct-Unique-Session-Id}'"
	}
}

#######################################################################
# Authentication Logging Queries
#######################################################################
# postauth_query                - Insert some info after authentication
#######################################################################

post-auth {
	# Write SQL queries to a logfile. This is potentially useful for bulk inserts
#	logfile = ${logdir}/post-auth.sql

	query = "\
		INSERT INTO ${..postauth_table} \
			(username, pass, reply, authdate ${..class.column_name}) \
		VALUES(\
			'%{User-Name}', \
			'%{%{User-Password}:-%{Chap-Password}}', \
			'%{reply:Packet-Type}', \
			'%S.%M' \
			${..class.reply_xlat})"
}

simul_count_query = "SELECT COUNT(*) FROM ${acct_table1} WHERE username = '%{SQL-User-Name}' AND acctstoptime IS NULL"
EOF
"$PATCH" "$tmp/postauth.conf"
assert_sane "$tmp/postauth.conf" "post-auth"
if grep -Eq '^post-auth[[:space:]]*[{]' "$tmp/postauth.conf"; then
  fail "post-auth: upstream credential-writing section survived patching"
fi
if grep -qF -e '%{User-Password}' -e '%{Chap-Password}' "$tmp/postauth.conf"; then
  fail "post-auth: a password translation remains in queries.conf"
fi
# Deleting the section must not swallow the neighbours around it.
grep -q 'FROM ${authcheck_table}' "$tmp/postauth.conf" \
  || fail "post-auth: authorize query must be untouched"
grep -q 'column_name =' "$tmp/postauth.conf" \
  || fail "post-auth: class section must be untouched"
grep -q "callingstationid" "$tmp/postauth.conf" \
  || fail "post-auth: simul_count_query following the section must survive"
# accounting{} has an INDENTED post-auth subsection writing to radacct. It is
# not a credential log; deleting it (or everything after it) breaks accounting,
# which a column-0-agnostic strip once did.
grep -q 'INSERT INTO ${....acct_table1}' "$tmp/postauth.conf" \
  || fail "post-auth: nested accounting post-auth subsection must be preserved"
grep -q 'UPDATE ${....acct_table2}' "$tmp/postauth.conf" \
  || fail "post-auth: accounting stop query must be preserved"

# Patching twice must not eat more of the file. Blank lines are excluded
# because the pre-existing simul_count_query rewrite appends one per run.
grep -q '^# syntropy: upstream post-auth section removed' "$tmp/postauth.conf" \
  || fail "post-auth: removal should be documented in place"
cp "$tmp/postauth.conf" "$tmp/postauth.once"
"$PATCH" "$tmp/postauth.conf"
grep -v '^[[:space:]]*$' "$tmp/postauth.once" > "$tmp/pass1"
grep -v '^[[:space:]]*$' "$tmp/postauth.conf" > "$tmp/pass2"
cmp -s "$tmp/pass1" "$tmp/pass2" \
  || fail "post-auth: second patch run changed queries.conf again"

# The replacement statement is ours, and it has no pass column.
SQL_MODULE=raddb/mods-available/sql
grep -Eq '^[[:space:]]*post-auth[[:space:]]*[{]' "$SQL_MODULE" \
  || fail "sql module must own a post-auth statement"
grep -q '(username, reply, authdate)' "$SQL_MODULE" \
  || fail "sql module post-auth must insert username/reply/authdate only"
if grep -qF -e '%{User-Password}' -e '%{Chap-Password}' -e 'pass,' "$SQL_MODULE"; then
  fail "sql module post-auth must not reference a password"
fi
grep -q '${..postauth_table}' "$SQL_MODULE" \
  || fail "sql module post-auth must target the configured postauth_table"

# --- AAA-02: the entrypoint must fail loud, not report a fake success ------
if grep -q "redacted User-Password" docker-entrypoint.sh; then
  fail "docker-entrypoint.sh must not claim to redact User-Password again"
fi
grep -qF '%{User-Password:-%{Chap-Password}}' docker-entrypoint.sh \
  && fail "docker-entrypoint.sh must not keep the redaction sed that never matched"
for needle in 'could not remove the upstream post-auth section' 'password translation left in'; do
  grep -q "$needle" docker-entrypoint.sh \
    || fail "docker-entrypoint.sh missing fail-loud guard: $needle"
done

# Stock accounting-on matches nasipaddress only. The active query becomes a
# no-op. The disabled nasreload -query and the gigawords folds stay.
# A file with no accounting-on section is left alone by that rewrite.
cat > "$tmp/accton.conf" <<'EOF'
accounting {
	reference = "%{tolower:type.%{%{Acct-Status-Type}:-%{Request-Processing-Stage}}.query}"
	type {
		accounting-start {
			query = "\
				INSERT INTO ${....acct_table1} \
					(AcctInputOctets, AcctOutputOctets) \
				VALUES ( \
					'%{%{Acct-Input-Gigawords}:-0}'::bigint << 32, \
					'%{%{Acct-Output-Gigawords}:-0}'::bigint << 32)"
		}
		accounting-on {
			query = "\
				UPDATE ${....acct_table1} \
				SET \
					acctstoptime = NOW(), \
					acctterminatecause = 'NAS-Reboot' \
				WHERE acctstoptime IS NULL \
				AND nasipaddress = '%{%{NAS-IPv6-Address}:-%{NAS-IP-Address}}'"
			-query = "\
				INSERT INTO ${....nasreload_table} \
					(nasipaddress, reloadtime) \
				VALUES ('%{NAS-IP-Address}', NOW())"
		}
		accounting-off {
			query = "${..accounting-on.query}"
		}
	}
}
EOF
"$PATCH" "$tmp/accton.conf"
grep -q 'SELECT true WHERE false' "$tmp/accton.conf" \
  || fail "accounting-on: active query must be SELECT true WHERE false"
grep -c 'SELECT true WHERE false' "$tmp/accton.conf" | grep -qx 1 \
  || fail "accounting-on: no-op query must appear once"
grep -q "nasipaddress = '%{%{NAS-IPv6-Address}:-%{NAS-IP-Address}}'" "$tmp/accton.conf" \
  && fail "accounting-on: stock nasipaddress match must be removed"
grep -q 'INSERT INTO ${....nasreload_table}' "$tmp/accton.conf" \
  || fail "accounting-on: disabled nasreload -query must survive"
grep -q 'Acct-Input-Gigawords' "$tmp/accton.conf" \
  || fail "accounting-on: gigawords fold must survive"
grep -q 'Acct-Output-Gigawords' "$tmp/accton.conf" \
  || fail "accounting-on: output gigawords fold must survive"
grep -q 'accounting-start' "$tmp/accton.conf" \
  || fail "accounting-on: start query must survive"
grep -q 'query = "${..accounting-on.query}"' "$tmp/accton.conf" \
  || fail "accounting-off must keep inheriting accounting-on.query"
grep -q 'nasidentifier' "$tmp/accton.conf" \
  && fail "accounting-on: must not add nasidentifier"
cp "$tmp/accton.conf" "$tmp/accton.once"
"$PATCH" "$tmp/accton.conf"
grep -v '^[[:space:]]*$' "$tmp/accton.once" > "$tmp/accton.pass1"
grep -v '^[[:space:]]*$' "$tmp/accton.conf" > "$tmp/accton.pass2"
cmp -s "$tmp/accton.pass1" "$tmp/accton.pass2" \
  || fail "accounting-on: second patch run changed queries.conf again"

printf 'hello\n# no accounting section\n' > "$tmp/noacct.conf"
"$PATCH" "$tmp/noacct.conf"
grep -q 'SELECT true WHERE false' "$tmp/noacct.conf" \
  && fail "accounting-on: absent section must not gain a no-op query"
cp "$tmp/noacct.conf" "$tmp/noacct.once"
"$PATCH" "$tmp/noacct.conf"
grep -v '^[[:space:]]*$' "$tmp/noacct.once" > "$tmp/noacct.pass1"
grep -v '^[[:space:]]*$' "$tmp/noacct.conf" > "$tmp/noacct.pass2"
cmp -s "$tmp/noacct.pass1" "$tmp/noacct.pass2" \
  || fail "accounting-on: second run changed a file that has no accounting-on section"

echo "ok patch-sql-queries"
