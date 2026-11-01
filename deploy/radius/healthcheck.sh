#!/bin/sh
# Healthy only while FreeRADIUS is actually running (bad config = crash loop = fail)
# AND the AAA authorize path is readable by the radius role.
# Config is gated by `freeradius -XC` in the entrypoint, not by an HTTP probe.
#
# The process check alone was not enough: a missing SELECT grant on
# radreply_auth left the daemon running, parsing config cleanly, and rejecting
# every single user (audit AAA-01). See aaa-grant-probe.sh.
set -eu

# Refresh the mode file before the grant-probe cache can return early.
mode="${SYNTROPY_SITE_AUTHZ:-off}"
case "$mode" in
  off|shadow|enforce) ;;
  *) mode=off ;;
esac
printf '%s\n' "$mode" > /tmp/syntropy-site-authz

alive=0
if command -v pidof >/dev/null 2>&1; then
  pidof freeradius >/dev/null 2>&1 && alive=1
  [ "$alive" = 1 ] || { pidof radiusd >/dev/null 2>&1 && alive=1; }
fi
if [ "$alive" = 0 ] && command -v pgrep >/dev/null 2>&1; then
  pgrep -x freeradius >/dev/null 2>&1 && alive=1
  [ "$alive" = 1 ] || { pgrep -x radiusd >/dev/null 2>&1 && alive=1; }
  [ "$alive" = 1 ] || { pgrep -f '[f]reeradius -[fl]' >/dev/null 2>&1 && alive=1; }
fi
if [ "$alive" != 1 ]; then
  exit 1
fi

PROBE="$(dirname "$0")/aaa-grant-probe.sh"
if [ -x "$PROBE" ]; then
  # The grant set only changes on migration, so re-probe on an interval rather
  # than every 15s health tick. A successful probe is cached; failure always
  # re-runs so the container goes unhealthy immediately after a bad deploy.
  CACHE="${SYNTROPY_AAA_PROBE_CACHE:-/tmp/syntropy-aaa-probe.ok}"
  TTL="${SYNTROPY_AAA_PROBE_TTL:-300}"
  if [ -f "$CACHE" ] && [ "$(( $(date +%s) - $(stat -c %Y "$CACHE" 2>/dev/null || stat -f %m "$CACHE") ))" -lt "$TTL" ]; then
    exit 0
  fi
  if "$PROBE"; then
    : > "$CACHE"
    exit 0
  fi
  rm -f "$CACHE"
  echo "syntropy-radius: UNHEALTHY — AAA authorize-path grant probe failed (see message above)." >&2
  exit 1
fi

exit 0
