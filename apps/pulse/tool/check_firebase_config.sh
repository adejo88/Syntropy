#!/bin/sh
set -eu
flavor="${1:-}"
if [ "$flavor" != staging ] && [ "$flavor" != production ]; then
  echo "usage: sh tool/check_firebase_config.sh staging|production" >&2
  exit 2
fi
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
android="$root/android/app/src/$flavor/google-services.json"
ios="$root/ios/config/$flavor/GoogleService-Info.plist"
missing=0
for path in "$android" "$ios"; do
  if [ ! -f "$path" ]; then
    echo "missing $path" >&2
    missing=1
  fi
done
exit "$missing"
