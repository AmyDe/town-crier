#!/usr/bin/env bash
# Tests assert-no-placeholder-image.sh with a stubbed `az`.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/assert-no-placeholder-image.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

cat > "$WORK/bin/az" <<'STUB'
#!/usr/bin/env bash
echo "WARNING: The behavior of this command has been altered by an extension" >&2
args="$*"
case "$args" in
  "containerapp list "*) call=app-list ;;
  "containerapp job list "*) call=job-list ;;
  "containerapp show "*) call=app-show ;;
  "containerapp revision list "*) call=revision-list ;;
  "containerapp job show "*) call=job-show ;;
  *) echo "unexpected az call: $args" >&2; exit 2 ;;
esac
[ "$call" = "${FAKE_FAIL:-}" ] && exit 1

images() {
  case "$args" in
    *'containers[0]'*) printf '%s\n' "$1" | head -n 1 ;;
    *) printf '%s\n' "$1" ;;
  esac
}

case "$call" in
  app-list) [ -n "$FAKE_APPS" ] && echo "$FAKE_APPS" ;;
  job-list) [ -n "$FAKE_JOBS" ] && echo "$FAKE_JOBS" ;;
  app-show) images "$FAKE_TEMPLATE" ;;
  revision-list)
    images "$FAKE_LIVE_REVISION"
    case "$args" in
      *'trafficWeight > `0`'*) ;;
      *) images "$FAKE_IDLE_REVISION" ;;
    esac
    ;;
  job-show) images "$FAKE_JOB" ;;
esac
exit 0
STUB
chmod +x "$WORK/bin/az"

GOOD=reg.azurecr.io/app@sha256:aaa
SEED=mcr.microsoft.com/k8se/quickstart:latest

fail=0
check() {
  if [ "$2" != "$3" ]; then echo "FAIL: $1 (got '$2', want '$3')"; fail=1; else echo "ok: $1"; fi
}
run() {
  env PATH="$WORK/bin:$PATH" RG=rg FAKE_APPS=ca-api FAKE_JOBS=job-poll \
    FAKE_TEMPLATE="$GOOD" FAKE_LIVE_REVISION="$GOOD" FAKE_IDLE_REVISION="$GOOD" FAKE_JOB="$GOOD" \
    "$@" bash "$SCRIPT" > "$WORK/out" 2>&1
}
errors() {
  grep -c "^::error::.*$1" "$WORK/out"
}

run; rc=$?
check "all clean: exit" "$rc" 0

run FAKE_TEMPLATE="$SEED"; rc=$?
check "app template placeholder: exit" "$rc" 1
check "app template placeholder: names app" "$(errors 'ca-api (template)')" 1

run FAKE_LIVE_REVISION="$SEED"; rc=$?
check "live revision placeholder: exit" "$rc" 1
check "live revision placeholder: names app" "$(errors 'ca-api (revision serving traffic)')" 1

run FAKE_IDLE_REVISION="$SEED"; rc=$?
check "zero-weight placeholder revision: exit" "$rc" 0

run FAKE_JOB="$SEED"; rc=$?
check "job placeholder: exit" "$rc" 1
check "job placeholder: names job" "$(errors 'job-poll')" 1

run FAKE_JOB="$GOOD
$SEED"; rc=$?
check "second container placeholder: exit" "$rc" 1

run FAKE_JOBS="job-poll
job-digest" FAKE_JOB="$SEED"; rc=$?
check "two offending jobs: one error each" "$(errors 'placeholder image')" 2

run FAKE_APPS=; rc=$?
check "empty apps list: exit" "$rc" 1
check "empty apps list: error" "$(errors 'No Container Apps found')" 1

run FAKE_JOBS=; rc=$?
check "empty jobs list: exit" "$rc" 1
check "empty jobs list: error" "$(errors 'No Container App Jobs found')" 1

for call in app-list job-list app-show revision-list job-show; do
  run FAKE_FAIL="$call"; rc=$?
  check "az $call fails: exit" "$rc" 1
  check "az $call fails: error" "$(errors 'Could not')" 1
done

exit "$fail"
