#!/bin/sh
# Healthy only while FreeRADIUS is actually running (bad config = crash loop = fail).
set -eu
if command -v pidof >/dev/null 2>&1; then
  pidof freeradius >/dev/null 2>&1 && exit 0
  pidof radiusd >/dev/null 2>&1 && exit 0
fi
if command -v pgrep >/dev/null 2>&1; then
  pgrep -x freeradius >/dev/null 2>&1 && exit 0
  pgrep -x radiusd >/dev/null 2>&1 && exit 0
  pgrep -f '[f]reeradius -[fl]' >/dev/null 2>&1 && exit 0
fi
exit 1
