#!/usr/bin/env bash
# Tests play-pubsub-setup.sh with a stubbed `gcloud`.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/play-pubsub-setup.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

# Resources exist once created; $FAKE/state holds one line for each.
cat > "$WORK/bin/gcloud" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "$FAKE/calls"
[ -z "${FAKE_FAIL:-}" ] || case "$*" in *"$FAKE_FAIL"*) echo "PERMISSION_DENIED" >&2; exit 1 ;; esac
case "$*" in
  "projects describe"*) echo 123456789 ;;
  *" describe "*"value(topic)"*) echo "${FAKE_TOPIC:-projects/example-project/topics/play-rtdn-dev}" ;;
  *" describe "*) name="${4%%@*}"; grep -qx "$1 $2 $name" "$FAKE/state" ;;
  *" create "*) echo "$1 $2 $4" >> "$FAKE/state" ;;
esac
STUB
chmod +x "$WORK/bin/gcloud"

fail=0
check() {
  if [ "$2" != "$3" ]; then printf 'FAIL: %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fail=1; else echo "ok: $1"; fi
}
reset() { : > "$WORK/state"; }
setup() {
  : > "$WORK/calls"
  FAKE="$WORK" PATH="$WORK/bin:$PATH" "$BASH" "$SCRIPT" "$@" > "$WORK/stdout" 2> "$WORK/stderr"
}
calls() { grep -cF -- "$1" "$WORK/calls"; }
call() { grep -F -- "$1" "$WORK/calls"; }
says() { grep -qF -- "$1" "$WORK/$2" && echo yes; }

DEV_URL=https://api-dev.towncrierapp.uk/v1/webhooks/googleplay
PROD_URL=https://api.towncrierapp.uk/v1/webhooks/googleplay
DEV_PUSH=play-rtdn-push-dev@example-project.iam.gserviceaccount.com
SETTINGS="--project=example-project --push-endpoint=$DEV_URL --push-auth-service-account=$DEV_PUSH --push-auth-token-audience=$DEV_URL --ack-deadline=60 --expiration-period=never --message-retention-duration=7d --min-retry-delay=10s --max-retry-delay=600s"

for args in "" "example-project" "dev" "example-project staging" "Example dev" "dev example-project" "example-project dev extra" "--force example-project dev"; do
  reset
  # shellcheck disable=SC2086 # each case is a list of arguments
  setup $args
  check "usage error for '$args'" "$? $(says Usage: stderr) $(wc -l < "$WORK/calls" | tr -d ' ')" "2 yes 0"
done

setup --help
check "help exits 0 on stdout" "$? $(says Usage: stdout)" "0 yes"

reset
setup example-project dev
check "first run succeeds" "$?" "0"
check "creates the topic" "$(call "topics create")" "pubsub topics create play-rtdn-dev --project=example-project"
check "lets Google Play publish" "$(call "topics add-iam-policy-binding")" \
  "pubsub topics add-iam-policy-binding play-rtdn-dev --project=example-project --member=serviceAccount:google-play-developer-notifications@system.gserviceaccount.com --role=roles/pubsub.publisher"
check "creates the push account" "$(calls "service-accounts create play-rtdn-push-dev")" "1"
check "lets Pub/Sub sign as the push account only" "$(call "service-accounts add-iam-policy-binding")" \
  "iam service-accounts add-iam-policy-binding $DEV_PUSH --project=example-project --member=serviceAccount:service-123456789@gcp-sa-pubsub.iam.gserviceaccount.com --role=roles/iam.serviceAccountTokenCreator"
check "grants nothing on the project" "$(calls "projects add-iam-policy-binding")" "0"
check "creates the subscription" "$(call "subscriptions create")" \
  "pubsub subscriptions create play-rtdn-push-dev --topic=play-rtdn-dev $SETTINGS"
check "no dead letter topic" "$(calls "dead-letter-topic")" "0"
check "prints the audience" "$(says "town-crier:playRtdnAudience: $DEV_URL" stdout)" "yes"
check "prints the push account" "$(says "town-crier:playRtdnServiceAccount: $DEV_PUSH" stdout)" "yes"
check "prints the topic for Play Console" "$(says "Topic name: projects/example-project/topics/play-rtdn-dev" stdout)" "yes"

setup example-project dev
check "second run succeeds" "$?" "0"
check "second run creates nothing" "$(calls " create ")" "0"
check "second run sends every setting again" "$(call "subscriptions update")" \
  "pubsub subscriptions update play-rtdn-push-dev $SETTINGS --clear-dead-letter-policy"

FAKE_TOPIC=_deleted-topic_ setup example-project dev
check "a subscription on another topic is refused" "$? $(says "reads from _deleted-topic_" stderr) $(calls "subscriptions update")" "1 yes 0"

reset
FAKE_FAIL="topics create" setup example-project dev
check "a gcloud failure stops the run" \
  "$? $(says PERMISSION_DENIED stderr) $(says "run it again" stderr) $(says playRtdnAudience stdout) $(calls "service-accounts")" "1 yes yes  0"

reset
setup example-project prod
check "prod uses its own names and host" \
  "$(calls "topics create play-rtdn-prod") $(calls "subscriptions create play-rtdn-push-prod") $(calls "--push-auth-token-audience=$PROD_URL") $(calls dev.)" "1 1 1 0"

reset
setup --dry-run example-project dev
check "dry run calls nothing" "$? $(wc -l < "$WORK/calls" | tr -d ' ')" "0 0"
check "dry run prints every command" "$(grep -c '^gcloud ' "$WORK/stdout")" "5"
check "dry run prints the subscription command" \
  "$(says "gcloud pubsub subscriptions create play-rtdn-push-dev --topic=play-rtdn-dev $SETTINGS" stdout)" "yes"

exit "$fail"
