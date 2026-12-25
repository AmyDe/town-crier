#!/usr/bin/env bash
# Tests play-api.sh with a stubbed `curl` and a throwaway key.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/play-api.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

cat > "$WORK/bin/curl" <<'STUB'
#!/usr/bin/env bash
method=GET out="" url="" data=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -X) method="$2"; shift ;;
    -o) out="$2"; shift ;;
    --data-binary) data="${2#@}"; shift ;;
    https://*) url="$1" ;;
  esac
  shift
done
echo "$method $url" >> "$FAKE/calls"
status=200
case "$method $url" in
  *oauth2*) body='{"access_token":"token"}' ;;
  "POST "*/edits) body='{"id":"e1"}'; status="${FAKE_EDIT_STATUS:-200}" ;;
  "GET "*/tracks) body="$FAKE_TRACKS" ;;
  "GET "*/bundles) body="$FAKE_BUNDLES" ;;
  "POST "*/bundles*) body='{"versionCode":8}' ;;
  "PUT "*) cat "$data" >> "$FAKE/puts"; body='{}' ;;
  *:commit)
    body='{}'
    if [ -n "${FAKE_DRAFT:-}" ] && [ "$(jq -sr 'last | .releases[0].status' "$FAKE/puts")" = completed ]; then
      status=400 body='{"error":{"message":"Only releases with status draft may be created on draft app."}}'
    fi
    ;;
  *) body='{}' ;;
esac
[ "$status" = 200 ] || [ -n "${FAKE_DRAFT:-}" ] || body='{"error":{"message":"denied"}}'
printf '%s' "$body" > "$out"
printf '%s' "$status"
STUB
chmod +x "$WORK/bin/curl"

openssl genrsa -out "$WORK/key.pem" 2048 2> /dev/null
jq -n --rawfile key "$WORK/key.pem" '{client_email: "cd@example.com", private_key: $key}' > "$WORK/sa.json"
echo "bundle" > "$WORK/app.aab"
printf -- '- One\n- Two\n' > "$WORK/notes.txt"

fail=0
check() {
  if [ "$2" != "$3" ]; then echo "FAIL: $1 (got '$2', want '$3')"; fail=1; else echo "ok: $1"; fi
}
play() {
  : > "$WORK/calls"
  : > "$WORK/puts"
  FAKE="$WORK" PATH="$WORK/bin:$PATH" PLAY_SERVICE_ACCOUNT_FILE="$WORK/sa.json" \
    bash "$SCRIPT" "$@" > "$WORK/stdout" 2> "$WORK/stderr"
}

export FAKE_TRACKS='{"tracks":[{"track":"internal","releases":[{"versionCodes":["3","9"]}]},{"track":"closed-friends","releases":[{"versionCodes":["12"]}]},{"track":"production"}]}'
export FAKE_BUNDLES='{"bundles":[{"versionCode":3},{"versionCode":9}]}'
play next-version-code
check "highest on any track, plus one: exit" "$?" 0
check "highest on any track, plus one" "$(cat "$WORK/stdout")" 13

FAKE_BUNDLES='{"bundles":[{"versionCode":40}]}' play next-version-code
check "a bundle on no track counts" "$(cat "$WORK/stdout")" 41

FAKE_TRACKS='{"tracks":[{"track":"internal"}]}' FAKE_BUNDLES='{}' play next-version-code
check "no version code fails" "$?" 1
check "no version code prints nothing" "$(cat "$WORK/stdout")" ""

FAKE_EDIT_STATUS=403 play next-version-code
check "a refused read fails" "$?" 1
check "a refused read prints nothing" "$(cat "$WORK/stdout")" ""
check "a refused read says why" "$(grep -c '::error::.*HTTP 403: denied' "$WORK/stderr")" 1

FAKE_TRACKS='{}' play next-version-code
check "a reply without tracks fails" "$?" 1

play upload-internal "$WORK/app.aab" "$WORK/notes.txt"
check "upload: exit" "$?" 0
check "upload: the internal track only" "$(grep -o 'tracks/.*' "$WORK/calls")" "tracks/internal"
check "upload: release" "$(jq -c '[.track, .releases[0].versionCodes, .releases[0].status, .releases[0].releaseNotes[0].text]' "$WORK/puts")" \
  '["internal",["8"],"completed","- One\n- Two"]'
check "upload: committed" "$(grep -c ':commit$' "$WORK/calls")" 1

FAKE_DRAFT=1 play upload-internal "$WORK/app.aab" "$WORK/notes.txt"
check "draft app: exit" "$?" 0
check "draft app: falls back to a draft release" "$(jq -sr 'map(.releases[0].status) | join(",")' "$WORK/puts")" "completed,draft"

FAKE_EDIT_STATUS=403 play upload-internal "$WORK/app.aab" "$WORK/notes.txt"
check "a refused upload fails" "$?" 1

play upload-internal "$WORK/app.aab" "$WORK/notes.txt" production
check "an extra argument cannot pick a track" "$(grep -o 'tracks/.*' "$WORK/calls")" "tracks/internal"

exit "$fail"
