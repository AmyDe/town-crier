#!/usr/bin/env bash
# Reads `az containerapp env certificate list` JSON on stdin. Exits 1 if any
# cert expires within $1 days (default 30) or reports no expirationDate
# (ACA managed certs never do, so a null date is a deliberate tripwire).
set -euo pipefail

threshold_days="${1:-30}"
summary="${GITHUB_STEP_SUMMARY:-/dev/null}"
now=$(date -u +%s)

rows=$(jq -r --argjson now "$now" '
  .[] | [.name, (.properties.expirationDate // ""),
    (if .properties.expirationDate then
      (((.properties.expirationDate | sub("(\\.[0-9]+)?(Z|[+-][0-9][0-9]:[0-9][0-9])?$"; "Z") | fromdate) - $now) / 86400 | floor | tostring)
     else "" end)] | @tsv')

{
  echo "| Certificate | Expires | Days left |"
  echo "|---|---|---|"
} >> "$summary"

failed=0
count=0
while IFS=$'\t' read -r name expires days; do
  [ -n "$name" ] || continue
  count=$((count + 1))
  echo "| $name | ${expires:-none} | ${days:-n/a} |" >> "$summary"
  printf '%s\t%s\t%s\n' "$name" "${expires:-none}" "${days:-n/a}"
  if [ -z "$expires" ]; then
    echo "::error::Certificate $name has no expirationDate (managed cert?). Expected an uploaded certificate with a known expiry."
    failed=1
  elif [ "$days" -lt "$threshold_days" ]; then
    echo "::error::Certificate $name expires in $days days ($expires), under the $threshold_days-day threshold."
    failed=1
  fi
done <<< "$rows"

if [ "$count" -eq 0 ]; then
  echo "::error::No certificates returned for the environment."
  failed=1
fi

exit "$failed"
