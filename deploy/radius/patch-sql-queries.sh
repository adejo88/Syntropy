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

if ! grep -Eq '^[[:space:]]*simul_count_query[[:space:]]*=' "$tmp"; then
  printf '\nsimul_count_query = "SELECT COUNT(*) FROM ${acct_table1} WHERE username = '"'"'%%{SQL-User-Name}'"'"' AND acctstoptime IS NULL"\n' >> "$tmp"
fi

# cat-overwrite so a symlink (/etc/raddb → /etc/freeradius) keeps pointing at
# the file FreeRADIUS actually parses. mv would replace the link.
cat "$tmp" > "$q"
rm -f "$tmp"
