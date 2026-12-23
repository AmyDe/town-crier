#!/usr/bin/env bash
# Tests select-jobs.sh with a stubbed `az`.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/select-jobs.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

cat > "$WORK/bin/az" <<'STUB'
#!/usr/bin/env bash
[ -z "${FAKE_AZ_FAIL:-}" ] || exit 1
printf '%s\n' $FAKE_JOBS
STUB
chmod +x "$WORK/bin/az"

fail=0
check() {
  if [ "$2" != "$3" ]; then echo "FAIL: $1 (got '$2', want '$3')"; fail=1; else echo "ok: $1"; fi
}
run() {
  : > "$WORK/env"
  env PATH="$WORK/bin:$PATH" GITHUB_ENV="$WORK/env" RG=rg SUFFIX=prod JOBS="poll digest new" "$@" bash "$SCRIPT" > "$WORK/out" 2>&1
}
selected() { sed -n 's/^SELECTED_JOBS=//p' "$WORK/env"; }

run OPTIONAL=new FAKE_JOBS="job-tc-poll-prod job-tc-digest-prod job-tc-new-prod"; rc=$?
check "optional job exists: exit" "$rc" 0
check "optional job exists: kept" "$(selected)" "poll digest new"

run OPTIONAL=new FAKE_JOBS="job-tc-poll-prod job-tc-digest-prod"; rc=$?
check "optional job missing: exit" "$rc" 0
check "optional job missing: skipped" "$(selected)" "poll digest"

run OPTIONAL=new FAKE_JOBS="job-tc-poll-prod"; rc=$?
check "required job missing: still selected" "$(selected)" "poll digest"

run OPTIONAL= FAKE_AZ_FAIL=1; rc=$?
check "no optional jobs: no az call" "$rc" 0
check "no optional jobs: all kept" "$(selected)" "poll digest new"

run OPTIONAL=new FAKE_AZ_FAIL=1; rc=$?
check "list fails: exit" "$rc" 1

exit "$fail"
