#!/usr/bin/env bash
# The only two Google Play operations of cd-android-play.yml, on the Android
# Publisher REST API, with curl, openssl and jq so that no third-party code
# handles the service account key.
#
# Usage:
#   play-api.sh next-version-code
#       Prints the highest version code on any track or bundle, plus one.
#   play-api.sh upload-internal <bundle.aab> <release-notes-file>
#       Uploads the bundle and releases it to the internal track. No argument
#       or variable selects another track.
#
# Needs PLAY_SERVICE_ACCOUNT_FILE: the service account JSON key.
set -euo pipefail

PACKAGE="uk.towncrierapp.mobile"
TOKEN_URL="https://oauth2.googleapis.com/token"
API="https://androidpublisher.googleapis.com/androidpublisher/v3/applications/$PACKAGE"
UPLOAD_API="https://androidpublisher.googleapis.com/upload/androidpublisher/v3/applications/$PACKAGE"
MAX_VERSION_CODE=2100000000

umask 077
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

die() {
  echo "::error::$*" >&2
  exit 1
}

b64url() {
  openssl base64 -A | tr '+/' '-_' | tr -d '='
}

# call <curl args...>: the response body lands in $WORK/body. Fails on a non-2xx
# status.
call() {
  local status
  status="$(curl -sS --max-time 600 -o "$WORK/body" -w '%{http_code}' "$@")" || return 1
  [[ "$status" == 2* ]] || {
    printf 'HTTP %s: %s\n' "$status" "$(jq -r '.error.message? // .error_description? // .error? // "no error message"' "$WORK/body" 2>/dev/null || echo 'unreadable body')" > "$WORK/error"
    return 1
  }
}

api() {
  call -H "@$WORK/auth" "$@"
}

last_error() {
  cat "$WORK/error" 2>/dev/null || echo "the request did not complete"
}

sign_in() {
  local key="${PLAY_SERVICE_ACCOUNT_FILE:?PLAY_SERVICE_ACCOUNT_FILE is not set}" email now claims unsigned
  email="$(jq -er '.client_email' "$key" 2>/dev/null)" || die "PLAY_SERVICE_ACCOUNT_JSON is not a service account key: no client_email."
  jq -er '.private_key' "$key" > "$WORK/key.pem" 2>/dev/null || die "PLAY_SERVICE_ACCOUNT_JSON is not a service account key: no private_key."
  now="$(date +%s)"
  claims="$(jq -cn --arg iss "$email" --arg aud "$TOKEN_URL" --argjson now "$now" \
    '{iss: $iss, scope: "https://www.googleapis.com/auth/androidpublisher", aud: $aud, iat: $now, exp: ($now + 3600)}')"
  unsigned="$(printf '%s' '{"alg":"RS256","typ":"JWT"}' | b64url).$(printf '%s' "$claims" | b64url)"
  printf '%s.%s' "$unsigned" "$(printf '%s' "$unsigned" | openssl dgst -sha256 -sign "$WORK/key.pem" | b64url)" > "$WORK/jwt"
  call -X POST "$TOKEN_URL" \
    --data-urlencode "grant_type=urn:ietf:params:oauth:grant-type:jwt-bearer" \
    --data-urlencode "assertion@$WORK/jwt" || die "Google rejected the service account: $(last_error)"
  local token
  token="$(jq -er '.access_token' "$WORK/body")" || die "Google returned no access token."
  echo "::add-mask::$token" >&2
  printf 'Authorization: Bearer %s\n' "$token" > "$WORK/auth"
}

open_edit() {
  api -X POST -H 'Content-Type: application/json' -d '{}' "$API/edits" \
    || die "Cannot read Google Play for $PACKAGE: $(last_error). The app must exist, with its first bundle uploaded by hand, and the service account must be invited under Users and permissions."
  EDIT="$(jq -er '.id' "$WORK/body")" || die "Google Play returned no edit id."
}

next_version_code() {
  local highest
  sign_in
  open_edit
  api "$API/edits/$EDIT/tracks" || die "Cannot list the Play tracks: $(last_error)"
  jq -e '.tracks | type == "array"' "$WORK/body" > /dev/null || die "Google Play returned no track list."
  cp "$WORK/body" "$WORK/tracks"
  # A bundle that is on no track still uses up its version code.
  api "$API/edits/$EDIT/bundles" || die "Cannot list the Play bundles: $(last_error)"
  highest="$(jq -es '[(.[0].tracks[].releases[]?.versionCodes[]? | tonumber), (.[1].bundles[]?.versionCode)] | max // empty' "$WORK/tracks" "$WORK/body")" \
    || die "Google Play holds no version code for $PACKAGE. Upload the first bundle by hand (manual run, mode build-only)."
  api -X DELETE "$API/edits/$EDIT" || echo "::warning::Could not discard the read-only edit: $(last_error)" >&2
  [ "$highest" -lt "$MAX_VERSION_CODE" ] || die "The highest version code, $highest, is at Google Play's limit."
  echo $((highest + 1))
}

# release <bundle> <notes-file> <status>: one edit, committed as a whole.
release() {
  local code
  open_edit
  api -X POST -H 'Content-Type: application/octet-stream' --data-binary "@$1" \
    "$UPLOAD_API/edits/$EDIT/bundles?uploadType=media" || return 1
  code="$(jq -er '.versionCode' "$WORK/body")" || return 1
  jq -n --arg code "$code" --arg status "$3" --rawfile notes "$2" \
    '{track: "internal", releases: [{versionCodes: [$code], status: $status, releaseNotes: [{language: "en-GB", text: ($notes | rtrimstr("\n"))}]}]}' \
    > "$WORK/track.json" || return 1
  api -X PUT -H 'Content-Type: application/json' --data-binary "@$WORK/track.json" "$API/edits/$EDIT/tracks/internal" || return 1
  api -X POST -H 'Content-Length: 0' "$API/edits/$EDIT:commit" || return 1
  echo "Version code $code is on the internal track with status $3."
}

upload_internal() {
  [ -f "$1" ] || die "No bundle at $1."
  [ -f "$2" ] || die "No release notes at $2."
  sign_in
  release "$1" "$2" completed && return
  # Play refuses a completed release while the app itself is still a draft.
  grep -qi 'draft app' "$WORK/error" 2>/dev/null || die "Upload failed: $(last_error)"
  release "$1" "$2" draft || die "Upload failed: $(last_error)"
  echo "::warning::The app is still a draft in Play Console, so the release is a draft. Roll it out by hand in the internal testing track."
}

case "${1:-}" in
  next-version-code) next_version_code ;;
  upload-internal) upload_internal "${2:?bundle path}" "${3:?release notes path}" ;;
  *) die "Usage: play-api.sh next-version-code | upload-internal <bundle.aab> <release-notes-file>" ;;
esac
