#!/usr/bin/env bash
# Decides whether cd-android-play.yml can publish, from which secrets exist.
#
# Reads RUN_MODE (tag, upload or build-only) and one HAS_<SECRET name> variable
# per secret, "true" or "false". It never sees a secret value.
# Writes publish=true|false to GITHUB_OUTPUT. A tag run with no secret at all
# passes with publish=false, because the lane is not set up yet. Any other
# missing secret fails the run.
set -euo pipefail

BUILD_SECRETS=(ANDROID_UPLOAD_KEYSTORE ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_ALIAS ANDROID_KEY_PASSWORD MAPS_API_KEY)
ALL_SECRETS=(PLAY_SERVICE_ACCOUNT_JSON "${BUILD_SECRETS[@]}")

case "$RUN_MODE" in
  tag | upload) required=("${ALL_SECRETS[@]}") ;;
  build-only) required=("${BUILD_SECRETS[@]}") ;;
  *)
    echo "::error::Unknown RUN_MODE '$RUN_MODE'."
    exit 1
    ;;
esac

present() {
  local name="HAS_$1"
  [ "${!name:-false}" = "true" ]
}

any=false
for s in "${ALL_SECRETS[@]}"; do
  if present "$s"; then any=true; fi
done

missing=()
for s in "${required[@]}"; do
  present "$s" || missing+=("$s")
done

help="Add them at https://github.com/AmyDe/town-crier/settings/secrets/actions (see mobile/android/README.md, 'Play release')."

if [ "$RUN_MODE" = "tag" ] && [ "$any" = "false" ]; then
  echo "publish=false" >> "$GITHUB_OUTPUT"
  echo "::notice::Google Play is not set up yet, so nothing was built or uploaded. Missing secrets: ${missing[*]}. $help"
elif [ "${#missing[@]}" -gt 0 ]; then
  echo "::error::Missing secrets: ${missing[*]}. $help"
  exit 1
else
  echo "publish=true" >> "$GITHUB_OUTPUT"
fi
