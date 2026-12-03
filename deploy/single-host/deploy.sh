#!/usr/bin/env bash
# Ship the committed HEAD to a single-host Syntropy VPS and roll it out.
#
#   deploy/single-host/deploy.sh [deploy@HOST] [--install-units]
#
# - Ships `git archive HEAD` (clean tree required; nothing is pushed anywhere)
#   to /opt/syntropy/releases/<sha>, builds images ON the host tagged with the
#   short sha and labelled with the full revision, runs migrations as a
#   one-shot, flips /opt/syntropy/current, waits for every healthcheck, and
#   records /opt/syntropy/REVISION. A failed rollout re-points `current` at
#   the previous release and brings it back up.
# - First run on a host: SYNTROPY_BASE_DOMAIN must be set so generate-env.sh
#   can create /opt/syntropy/.env (secrets are generated there, never here).
# - --install-units (needs root@HOST key access) installs the backup timer.
set -euo pipefail

TARGET="${1:-${SYNTROPY_DEPLOY_TARGET:-deploy@173.212.201.114}}"
INSTALL_UNITS=0
for a in "$@"; do [ "$a" = "--install-units" ] && INSTALL_UNITS=1; done
HOST="${TARGET#*@}"
ROOT=/opt/syntropy
SSH=(ssh -o BatchMode=yes)

cd "$(git rev-parse --show-toplevel)"
if [ -n "$(git status --porcelain)" ] && [ "${ALLOW_DIRTY:-0}" != 1 ]; then
  echo "working tree is dirty; commit first (deploys ship HEAD only)" >&2
  exit 1
fi
SHA=$(git rev-parse HEAD)
TAG=$(git rev-parse --short=12 HEAD)
echo "deploying $TAG ($(git log -1 --format=%s)) to $TARGET"

git archive --format=tar HEAD | gzip -c | "${SSH[@]}" "$TARGET" \
  "set -e; rm -rf $ROOT/releases/$SHA.tmp; mkdir -p $ROOT/releases/$SHA.tmp && tar -xzf - -C $ROOT/releases/$SHA.tmp && rm -rf $ROOT/releases/$SHA && mv $ROOT/releases/$SHA.tmp $ROOT/releases/$SHA && echo $SHA > $ROOT/releases/$SHA/REVISION"

if [ "$INSTALL_UNITS" = 1 ]; then
  "${SSH[@]}" "root@$HOST" "set -e
    install -m 644 $ROOT/releases/$SHA/deploy/single-host/systemd/syntropy-backup.service /etc/systemd/system/
    install -m 644 $ROOT/releases/$SHA/deploy/single-host/systemd/syntropy-backup.timer /etc/systemd/system/
    systemctl daemon-reload
    systemctl enable --now syntropy-backup.timer >/dev/null
    systemctl list-timers syntropy-backup.timer --no-pager | head -3"
fi

"${SSH[@]}" "$TARGET" SHA="$SHA" TAG="$TAG" SYNTROPY_BASE_DOMAIN="${SYNTROPY_BASE_DOMAIN:-}" \
  SYNTROPY_PUBLIC_IP="${SYNTROPY_PUBLIC_IP:-$HOST}" 'bash -s' <<'REMOTE'
set -euo pipefail
ROOT=/opt/syntropy
REL="$ROOT/releases/$SHA"
# An empty shell variable would override the value in .env; drop it.
[ -n "${SYNTROPY_BASE_DOMAIN:-}" ] || unset SYNTROPY_BASE_DOMAIN
SH="$REL/deploy/single-host"
mkdir -p "$ROOT/bin"
install -m 755 "$SH/syntropy-compose.sh" "$ROOT/bin/syntropy-compose"
install -m 755 "$SH/backup.sh" "$ROOT/bin/syntropy-backup"
install -m 755 "$SH/restore-test.sh" "$ROOT/bin/syntropy-restore-test"
install -m 755 "$SH/first-admin.sh" "$ROOT/bin/syntropy-first-admin"

if [ ! -s "$ROOT/.env" ]; then
  [ -n "${SYNTROPY_BASE_DOMAIN:-}" ] || { echo "first deploy: set SYNTROPY_BASE_DOMAIN" >&2; exit 1; }
  "$SH/generate-env.sh"
fi

PREV=$(readlink "$ROOT/current" 2>/dev/null || true)
compose() { # release-dir tag sha args...
  local rel=$1 tag=$2 sha=$3; shift 3
  SYNTROPY_IMAGE_TAG=$tag SYNTROPY_REVISION=$sha docker compose -p syntropy \
    --env-file "$ROOT/.env" -f "$rel/deploy/single-host/docker-compose.yml" "$@"
}

echo "== migration preflight"
bash "$SH/preflight-migrations.sh" "$REL"

echo "== build $TAG"
compose "$REL" "$TAG" "$SHA" build --pull

echo "== roll out"
ln -sfn "$REL" "$ROOT/current.new" && mv -T "$ROOT/current.new" "$ROOT/current"
printf 'SYNTROPY_IMAGE_TAG=%s\nSYNTROPY_REVISION=%s\n' "$TAG" "$SHA" >"$ROOT/release.env.new"
if compose "$REL" "$TAG" "$SHA" up -d --remove-orphans --wait --wait-timeout 420; then
  mv "$ROOT/release.env.new" "$ROOT/release.env"
  echo "$SHA" >"$ROOT/REVISION"
  echo "$(date -Is) $SHA" >>"$ROOT/deploys.log"
else
  echo "rollout FAILED" >&2
  compose "$REL" "$TAG" "$SHA" ps -a >&2 || true
  rm -f "$ROOT/release.env.new"
  if [ -n "$PREV" ] && [ "$PREV" != "$REL" ] && [ -s "$ROOT/release.env" ]; then
    echo "rolling back to $PREV" >&2
    ln -sfn "$PREV" "$ROOT/current.new" && mv -T "$ROOT/current.new" "$ROOT/current"
    "$ROOT/bin/syntropy-compose" up -d --remove-orphans --wait --wait-timeout 420 || true
  fi
  exit 1
fi

echo "== migrations"
compose "$REL" "$TAG" "$SHA" logs --no-log-prefix migrate | tail -n 1
# Keep the five newest releases (never the live one).
ls -1dt "$ROOT"/releases/*/ | tail -n +6 | while read -r d; do
  [ "$(readlink -f "$d")" = "$(readlink -f "$ROOT/current")" ] || rm -rf "$d"
done
docker image prune -f >/dev/null
"$ROOT/bin/syntropy-compose" ps --format 'table {{.Service}}\t{{.Status}}'
echo "live revision: $(cat "$ROOT/REVISION")"
REMOTE
