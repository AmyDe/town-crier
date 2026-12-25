#!/usr/bin/env bash
# Lets a GitHub runner reach the shared Postgres server for one job.
#
#   open   Removes stale runner rules. If the server does not answer, adds a rule
#          for this runner's address and waits until it does.
#          Writes rule=<name> to GITHUB_OUTPUT when it adds one.
#          Only warns on failure: the migration itself decides whether the job fails.
#   close  Removes the rule named in RULE. Does nothing if RULE is empty.
#
# Env: GITHUB_OUTPUT, GITHUB_RUN_ID, GITHUB_RUN_ATTEMPT (open), RULE (close)
# Needs an az login that can write firewall rules.
set -euo pipefail

SERVER=psql-town-crier-shared
HOST="$SERVER.postgres.database.azure.com"
# az rest, because the arguments of `az postgres ... firewall-rule` differ between CLI versions.
RULES="/subscriptions/{subscriptionId}/resourceGroups/rg-town-crier-shared/providers/Microsoft.DBforPostgreSQL/flexibleServers/$SERVER/firewallRules"
API="api-version=2024-08-01"
PREFIX=gha-migrate
# Longer than the 35 minute job timeout, so a rule in use by a parallel run is never stale.
STALE_SECONDS=7200

warn() {
  echo "::warning::$1"
}

reachable() {
  python3 -c 'import socket, sys; socket.create_connection((sys.argv[1], 5432), 5).close()' "$HOST" 2>/dev/null
}

# Azure rejects a firewall change while another server operation runs.
retry() {
  local attempt
  for attempt in 1 2 3 4 5; do
    "$@" && return 0
    [ "$attempt" -eq 5 ] || sleep 10
  done
  return 1
}

delete_rule() {
  retry az rest --method delete --uri "$RULES/$1?$API" --output none
}

remove_stale() {
  local names name created now
  names="$(az rest --method get --uri "$RULES?$API" --query "value[].name" -o tsv)" || {
    warn "Could not list firewall rules on $SERVER, so stale runner rules were not removed"
    return 0
  }
  now="$(date +%s)"
  for name in $names; do
    [[ "$name" =~ ^$PREFIX-([0-9]+)-[0-9]+-[0-9]+$ ]] || continue
    created="${BASH_REMATCH[1]}"
    [ $((now - created)) -gt "$STALE_SECONDS" ] || continue
    echo "Removing stale rule $name"
    delete_rule "$name" || warn "Could not remove stale firewall rule $name on $SERVER"
  done
}

runner_ip() {
  local url ip
  for url in https://checkip.amazonaws.com https://api.ipify.org; do
    ip="$(curl -4 -fsS --max-time 10 "$url" | tr -d '[:space:]')" || continue
    if [[ "$ip" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ && "$ip" != 0.0.0.0 ]]; then
      echo "$ip"
      return 0
    fi
  done
  return 1
}

open_firewall() {
  : "${GITHUB_OUTPUT:?}" "${GITHUB_RUN_ID:?}" "${GITHUB_RUN_ATTEMPT:?}"
  remove_stale

  if reachable; then
    echo "$SERVER is reachable, no firewall rule needed"
    return 0
  fi

  local ip rule
  ip="$(runner_ip)" || {
    warn "$SERVER is not reachable and this runner's address could not be found"
    return 0
  }
  rule="$PREFIX-$(date +%s)-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"
  # Written before the rule exists, so close still removes it if this step dies part way.
  echo "rule=$rule" >> "$GITHUB_OUTPUT"
  echo "$SERVER is not reachable, adding firewall rule $rule"
  retry az rest --method put --uri "$RULES/$rule?$API" --output none \
    --body "{\"properties\":{\"startIpAddress\":\"$ip\",\"endIpAddress\":\"$ip\"}}" || {
    warn "Could not add firewall rule $rule on $SERVER"
    return 0
  }

  for _ in $(seq 1 24); do
    if reachable; then
      echo "$SERVER is reachable"
      return 0
    fi
    sleep 5
  done
  warn "$SERVER is still not reachable after adding firewall rule $rule"
}

close_firewall() {
  [ -n "${RULE:-}" ] || return 0
  if delete_rule "$RULE"; then
    echo "Removed firewall rule $RULE"
  else
    warn "Could not remove firewall rule $RULE on $SERVER. The next deploy after 2 hours removes it."
  fi
}

case "${1:-}" in
  open) open_firewall ;;
  close) close_firewall ;;
  *)
    echo "usage: pg-runner-firewall.sh open|close" >&2
    exit 2
    ;;
esac
