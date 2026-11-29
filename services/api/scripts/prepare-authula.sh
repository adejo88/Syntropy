#!/bin/sh
# Materialize patched Authula v1.51.0 for the API module.
# The patch is the source of the fix. The tree it produces is gitignored.
# Pass the patch path as the first argument. The default is the patch in internal/identity/authula.
set -eu
if [ -f go.mod ]; then
  modroot=$(pwd)
else
  script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
  modroot=$(CDPATH= cd -- "$script/.." && pwd)
  cd "$modroot"
fi
if [ ! -f "$modroot/go.mod" ]; then
  echo "prepare-authula: go.mod not found" >&2
  exit 1
fi

patch="${1:-}"
if [ -z "$patch" ]; then
  patch="$modroot/internal/identity/authula/v1.51.0-session-and-outage.patch"
fi
if [ ! -f "$patch" ]; then
  echo "prepare-authula: patch not found" >&2
  exit 1
fi

dest="$modroot/third_party/authula"
mod="$(go env GOMODCACHE)/github.com/!authula/authula@v1.51.0"
# Download from a throwaway module. The API go.mod replaces Authula with
# third_party/authula, so a download from this module would not fill the cache.
if [ ! -f "$mod/go.mod" ]; then
  fetch=$(mktemp -d)
  (
    cd "$fetch"
    go mod init syntropy.invalid/authula-fetch >/dev/null
    GOTOOLCHAIN=auto go get github.com/Authula/authula@v1.51.0
  )
  rm -rf "$fetch"
fi
if [ ! -f "$mod/go.mod" ]; then
  echo "prepare-authula: Authula v1.51.0 is not in the module cache" >&2
  exit 1
fi

rm -rf "$dest"
mkdir -p "$dest"
cp -R "$mod"/. "$dest"/
chmod -R u+w "$dest"
patch -d "$dest" -p1 < "$patch"
echo "patched Authula v1.51.0 at $dest"
