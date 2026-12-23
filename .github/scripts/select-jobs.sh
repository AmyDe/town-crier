#!/usr/bin/env bash
# Writes SELECTED_JOBS to GITHUB_ENV: JOBS minus any name in OPTIONAL that has
# no job-tc-<name>-<SUFFIX> Container App Job in RG.
# Env: JOBS OPTIONAL (space-separated names) SUFFIX RG GITHUB_ENV
set -euo pipefail

: "${JOBS:?}" "${SUFFIX:?}" "${RG:?}" "${GITHUB_ENV:?}"

selected=()
existing=""
if [ -n "${OPTIONAL:-}" ]; then
  existing="$(az containerapp job list --resource-group "$RG" --query "[].name" -o tsv)"
fi

for job in $JOBS; do
  if [[ " ${OPTIONAL:-} " == *" $job "* ]] && ! grep -qxF "job-tc-${job}-${SUFFIX}" <<<"$existing"; then
    echo "::warning::job-tc-${job}-${SUFFIX} does not exist, skipping"
    continue
  fi
  selected+=("$job")
done

echo "SELECTED_JOBS=${selected[*]}" >> "$GITHUB_ENV"
