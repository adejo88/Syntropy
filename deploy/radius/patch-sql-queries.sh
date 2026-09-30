#!/bin/sh
# Enable simul_count_query without uncommenting documentation comments.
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
# updates cease (RouterOS sends Acct-Interim-Interval=60s), so a device that
# roamed between APs (new Calling-Station-Id) is not locked out for the
# CloseStale window. COALESCE keeps old rows without acctupdatetime working.
printf '\nsimul_count_query = "SELECT COUNT(DISTINCT callingstationid) FROM ${acct_table1} WHERE username = '"'"'%%{SQL-User-Name}'"'"' AND acctstoptime IS NULL AND callingstationid <> '"'"'%%{Calling-Station-Id}'"'"' AND COALESCE(acctupdatetime, acctstarttime) > NOW() - INTERVAL '"'"'90 seconds'"'"'"\n' >> "$tmp"


# cat-overwrite so a symlink (/etc/raddb → /etc/freeradius) keeps pointing at
# the file FreeRADIUS actually parses. mv would replace the link.
cat "$tmp" > "$q"
rm -f "$tmp"
