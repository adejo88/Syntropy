#!/bin/sh
# Own the parts of upstream queries.conf that must never drift silently:
# the simul_count_query, the authorize reply source, and post-auth logging.
#
# Stock queries.conf has lines like:
#   # simul_count_query     - query for the number of current connections
# A blanket `sed` that stripped leading `# … simul_count_query` turned those
# into `simul_count_query - …`. FreeRADIUS then dies:
#   Expecting section start brace '{' after "simul_count_query -"
# and the NAS logs "RADIUS server is not responding".
set -eu

q=${1:-}
if [ -z "$q" ] || [ ! -f "$q" ] || [ ! -w "$q" ]; then
  exit 0
fi

tmp="${q}.syn.$$"
# Re-comment any already-uncommented doc line from the old sed.
sed -E 's/^([[:space:]]*)simul_count_query([[:space:]]+)-/\1# simul_count_query\2-/' "$q" > "$tmp"

# Remove any existing active simul_count_query definition (single or multi-line with backslash continuation)
awk '
  BEGIN { skip=0 }
  /^[[:space:]]*simul_count_query[[:space:]]*=/ {
    if ($0 ~ /\\$/) { skip=1 }
    next
  }
  skip {
    if ($0 !~ /\\$/) { skip=0 }
    next
  }
  { print }
' "$tmp" > "${tmp}.clean"
mv "${tmp}.clean" "$tmp"

# HP-06: count only live sessions — a session stops counting once interim
# updates cease (RouterOS sends Acct-Interim-Interval=60s; 150s allows two
# missed interims plus slack, inside CloseStale's 4m), so a device that
# roamed between APs (new Calling-Station-Id) is not locked out for the
# CloseStale window. COALESCE keeps old rows without acctupdatetime working.
printf '\nsimul_count_query = "SELECT COUNT(DISTINCT callingstationid) FROM ${acct_table1} WHERE username = '"'"'%%{SQL-User-Name}'"'"' AND acctstoptime IS NULL AND callingstationid <> '"'"'%%{Calling-Station-Id}'"'"' AND COALESCE(acctupdatetime, acctstarttime) > NOW() - INTERVAL '"'"'150 seconds'"'"'"\n' >> "$tmp"

# Point only authorize_reply_query at radreply_auth. Other statements keep radreply.
awk '
  BEGIN { inreply = 0 }
  /^[[:space:]]*authorize_reply_query[[:space:]]*=/ { inreply = 1 }
  inreply {
    gsub(/\$\{authreply_table\}/, "radreply_auth")
    if ($0 !~ /\\$/) { inreply = 0 }
  }
  { print }
' "$tmp" > "${tmp}.reply"
mv "${tmp}.reply" "$tmp"


# AAA-02: drop the upstream post-auth section wholesale. Our own statement lives
# in mods-available/sql, and FreeRADIUS resolves a query by first match, so
# leaving that one in place would keep writing cleartext passwords to
# radpostauth.pass. Keyed on the section name only -- never on the password
# string shape, which is what the old entrypoint sed got wrong in 3.2.8 (its
# pattern was a flat default, the shipped one nests) while still logging success.
#
# Column-0 only: accounting{} contains an INDENTED post-auth subsection that
# inserts into radacct. Stripping on any indentation deleted 343 lines of
# accounting queries from the shipped file.
awk '
  BEGIN { skip = 0 }
  !skip && /^post-auth[[:space:]]*[{]/ { skip = 1; next }
  skip && /^}/ {
    skip = 0
    print "# syntropy: upstream post-auth section removed (AAA-02)."
    print "# The password-free statement is in mods-available/sql."
    next
  }
  skip { next }
  { print }
' "$tmp" > "${tmp}.postauth"
mv "${tmp}.postauth" "$tmp"


# Enable the upstream Class opt-in (RFC 2866 §5.5): uncomment the three items
# in the `class { }` section so the default accounting start/interim/stop
# queries append `, Class` / ', %{Class}' and radacct persists the NAS-echoed
# Class (= Syntropy entitlement id, set at Access-Accept by radiuswriter).
# Upstream ships these lines commented; the values keep their double-quoted
# strings verbatim.
awk '
  /^[[:space:]]*class[[:space:]]*[{]/ { inclass = 1; print; next }
  inclass && /^[}]/ { inclass = 0; print; next }
  inclass && /^[[:space:]]*(column_name|packet_xlat|reply_xlat)[[:space:]]*=[[:space:]]*#/ {
    sub(/=[[:space:]]*#[[:space:]]*/, "= ")
    print
    next
  }
  { print }
' "$tmp" > "${tmp}.class"
mv "${tmp}.class" "$tmp"

# Stock accounting-on matches nasipaddress only. A shared CGNAT address would
# close another tenant. The active query becomes a no-op. accounting-off
# references accounting-on.query, so this covers both. The disabled nasreload
# -query stays. Unlang calls the definers; this file does not add
# radacct.nasidentifier.
awk '
  BEGIN { in_on = 0; skip = 0; replaced = 0 }
  /^[[:space:]]*accounting-on[[:space:]]*\{/ { in_on = 1; replaced = 0; print; next }
  in_on && /^[[:space:]]*\}/ { in_on = 0; print; next }
  skip {
    if ($0 !~ /\\$/) { skip = 0 }
    next
  }
  in_on && !replaced && /^[[:space:]]*query[[:space:]]*=/ {
    print "\tquery = \"SELECT true WHERE false\""
    replaced = 1
    if ($0 ~ /\\$/) { skip = 1 }
    next
  }
  { print }
' "$tmp" > "${tmp}.accton"
mv "${tmp}.accton" "$tmp"


# cat-overwrite so a symlink (/etc/raddb → /etc/freeradius) keeps pointing at
# the file FreeRADIUS actually parses. mv would replace the link.
cat "$tmp" > "$q"
rm -f "$tmp"
