#!/usr/bin/env bash
# Tests android-play-config.sh for every mode and state of the secrets.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/android-play-config.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

BUILD="ANDROID_UPLOAD_KEYSTORE ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_ALIAS ANDROID_KEY_PASSWORD MAPS_API_KEY"
ALL="PLAY_SERVICE_ACCOUNT_JSON $BUILD"

fail=0
check() {
  if [ "$2" != "$3" ]; then echo "FAIL: $1 (got '$2', want '$3')"; fail=1; else echo "ok: $1"; fi
}
# run <mode> <names of the secrets that exist>
run() {
  : > "$WORK/out"
  local vars=() s
  for s in $ALL; do
    if [[ " $2 " == *" $s "* ]]; then vars+=("HAS_$s=true"); else vars+=("HAS_$s=false"); fi
  done
  env "${vars[@]}" RUN_MODE="$1" GITHUB_OUTPUT="$WORK/out" bash "$SCRIPT" > "$WORK/log" 2>&1
}
# expect <name> <mode> <present> <exit> <output>
expect() {
  run "$2" "$3"
  check "$1: exit" "$?" "$4"
  check "$1: output" "$(cat "$WORK/out")" "$5"
}

expect "tag, none" tag "" 0 "publish=false"
check "tag, none: says what is missing" "$(grep -c '::notice::.*PLAY_SERVICE_ACCOUNT_JSON.*MAPS_API_KEY' "$WORK/log")" 1
expect "tag, only the Maps key" tag "MAPS_API_KEY" 0 "publish=false"
expect "tag, all but the service account" tag "$BUILD" 0 "publish=false"
check "tag, no service account: names it" "$(grep -c '::notice::.*Missing secrets: PLAY_SERVICE_ACCOUNT_JSON\. ' "$WORK/log")" 1
expect "tag, only the service account" tag "PLAY_SERVICE_ACCOUNT_JSON" 1 ""
check "tag, only the service account: names the build secrets" "$(grep -c "::error::Missing secrets: $BUILD\. " "$WORK/log")" 1
expect "tag, one build secret missing" tag "${ALL% MAPS_API_KEY}" 1 ""
expect "tag, all" tag "$ALL" 0 "publish=true"
expect "upload, none" upload "" 1 ""
expect "upload, some" upload "$BUILD" 1 ""
expect "upload, all" upload "$ALL" 0 "publish=true"
expect "build only, none" build-only "" 1 ""
expect "build only, service account only" build-only "PLAY_SERVICE_ACCOUNT_JSON" 1 ""
expect "build only, some" build-only "MAPS_API_KEY" 1 ""
expect "build only, no service account" build-only "$BUILD" 0 "publish=true"
expect "build only, all" build-only "$ALL" 0 "publish=true"
expect "unknown mode" production "$ALL" 1 ""

exit "$fail"
