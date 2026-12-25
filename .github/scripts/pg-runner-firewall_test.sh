#!/usr/bin/env bash
# Tests pg-runner-firewall.sh with stubbed `az`, `curl`, `python3` and `sleep`.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/pg-runner-firewall.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

cat > "$WORK/bin/az" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "$WORK/az.log"
[ "$1" = rest ] || { echo "unexpected az call: $*" >&2; exit 2; }
method="$3"
if [ "$method" = "${FAKE_BUSY_ONCE:-}" ] && [ ! -e "$WORK/busy" ]; then touch "$WORK/busy"; exit 1; fi
[ "$method" = "${FAKE_FAIL:-}" ] && exit 1
case "$method" in
  get) printf '%s\n' ${FAKE_RULES:-} ;;
  put) touch "$WORK/rule-added" ;;
esac
exit 0
STUB

cat > "$WORK/bin/python3" <<'STUB'
#!/usr/bin/env bash
case "$FAKE_REACHABLE" in
  always) exit 0 ;;
  after-rule) [ -e "$WORK/rule-added" ] ;;
  never) exit 1 ;;
esac
STUB

cat > "$WORK/bin/curl" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *checkip.amazonaws.com*) [ -n "${FAKE_IP1-}" ] && echo "$FAKE_IP1" ;;
  *) [ -n "${FAKE_IP2-}" ] && echo "$FAKE_IP2" ;;
esac
STUB

printf '#!/usr/bin/env bash\nexit 0\n' > "$WORK/bin/sleep"
chmod +x "$WORK/bin/"*

fail=0
check() {
  if [ "$2" != "$3" ]; then echo "FAIL: $1 (got '$2', want '$3')"; fail=1; else echo "ok: $1"; fi
}
run() {
  local mode="$1"
  shift
  rm -f "$WORK/az.log" "$WORK/rule-added" "$WORK/busy" "$WORK/output"
  touch "$WORK/az.log" "$WORK/output"
  env PATH="$WORK/bin:$PATH" WORK="$WORK" GITHUB_OUTPUT="$WORK/output" GITHUB_RUN_ID=42 GITHUB_RUN_ATTEMPT=1 \
    FAKE_REACHABLE=after-rule FAKE_IP1=203.0.113.7 "$@" bash "$SCRIPT" "$mode" > "$WORK/out" 2>&1
}
calls() { grep -c -- "--method $1 " "$WORK/az.log"; }
said() { grep -c -- "$1" "$WORK/out"; }

run open FAKE_REACHABLE=always; rc=$?
check "reachable: exit" "$rc" 0
check "reachable: adds no rule" "$(calls put)" 0
check "reachable: no output" "$(wc -c < "$WORK/output" | tr -d ' ')" 0

run open; rc=$?
check "blocked: exit" "$rc" 0
check "blocked: adds one rule" "$(calls put)" 1
check "blocked: rule covers only this address" \
  "$(grep -c '"startIpAddress":"203.0.113.7","endIpAddress":"203.0.113.7"' "$WORK/az.log")" 1
rule="$(sed -n 's/^rule=//p' "$WORK/output")"
check "blocked: rule name" "$([[ "$rule" =~ ^gha-migrate-[0-9]+-42-1$ ]] && echo yes)" yes
check "blocked: output names the added rule" "$(grep -c "firewallRules/$rule?" "$WORK/az.log")" 1

run open FAKE_BUSY_ONCE=put; rc=$?
check "server busy once: exit" "$rc" 0
check "server busy once: retries" "$(calls put)" 2

run open FAKE_FAIL=put; rc=$?
check "rule rejected: leaves the verdict to the migration" "$rc" 0
check "rule rejected: warns" "$(said '::warning::Could not add firewall rule')" 1
check "rule rejected: output still names the rule" "$(grep -c '^rule=gha-migrate-' "$WORK/output")" 1

run open FAKE_REACHABLE=never; rc=$?
check "never reachable: leaves the verdict to the migration" "$rc" 0
check "never reachable: warns" "$(said '::warning::.*still not reachable')" 1
check "never reachable: output still names the rule" "$(grep -c '^rule=gha-migrate-' "$WORK/output")" 1

run open FAKE_IP1= FAKE_IP2=198.51.100.9; rc=$?
check "address fallback: exit" "$rc" 0
check "address fallback: uses the second service" "$(grep -c '198.51.100.9' "$WORK/az.log")" 1

for bad in "" "<html>" 0.0.0.0 "2001:db8::1"; do
  run open FAKE_IP1="$bad" FAKE_IP2=; rc=$?
  check "address '$bad': exit" "$rc" 0
  check "address '$bad': warns" "$(said '::warning::.*address could not be found')" 1
  check "address '$bad': adds no rule" "$(calls put)" 0
done

now="$(date +%s)"
stale="gha-migrate-$((now - 9000))-7-1"
fresh="gha-migrate-$((now - 600))-8-1"
run open FAKE_REACHABLE=always FAKE_RULES="allow-azure-services dev-workstation gha-migrate-x $stale $fresh"; rc=$?
check "stale rules: exit" "$rc" 0
check "stale rules: removes exactly one" "$(calls delete)" 1
check "stale rules: removes the old runner rule" "$(grep -c -- "--method delete .*firewallRules/$stale?" "$WORK/az.log")" 1

run open FAKE_REACHABLE=always FAKE_FAIL=get; rc=$?
check "list fails: exit" "$rc" 0
check "list fails: warns" "$(said '::warning::Could not list')" 1

run close RULE=; rc=$?
check "close without a rule: exit" "$rc" 0
check "close without a rule: no calls" "$(wc -l < "$WORK/az.log" | tr -d ' ')" 0

run close RULE=gha-migrate-1-42-1; rc=$?
check "close: exit" "$rc" 0
check "close: removes the rule" "$(grep -c -- '--method delete .*firewallRules/gha-migrate-1-42-1?' "$WORK/az.log")" 1

run close RULE=gha-migrate-1-42-1 FAKE_FAIL=delete; rc=$?
check "close fails: does not fail the deploy" "$rc" 0
check "close fails: warns" "$(said '::warning::Could not remove')" 1

run nonsense; rc=$?
check "unknown mode: exit" "$rc" 2

exit "$fail"
