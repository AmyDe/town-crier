#!/usr/bin/env bash
# Fails if any Container App or Container App Job in RG runs the Pulumi seed image.
# Env: RG
set -euo pipefail

: "${RG:?}"

FIX="Dev: re-run CD Dev via workflow_dispatch. Prod: check it is in the jobs: list of the deploy-worker-jobs step, then re-run the release's failed or all jobs."

die() {
  echo "::error::$1"
  exit 1
}

bad=0
check() {
  case "$2" in
    *k8se/quickstart*)
      echo "::error::$1 runs the placeholder image. $FIX"
      bad=1
      ;;
  esac
}

# Every az call needs its own `|| die`: errexit is easy to lose around command substitution.
apps="$(az containerapp list --resource-group "$RG" --query "[].name" -o tsv)" ||
  die "Could not list Container Apps in $RG"
jobs="$(az containerapp job list --resource-group "$RG" --query "[].name" -o tsv)" ||
  die "Could not list Container App Jobs in $RG"
[ -n "$apps" ] || die "No Container Apps found in $RG"
[ -n "$jobs" ] || die "No Container App Jobs found in $RG"

for app in $apps; do
  template="$(az containerapp show --name "$app" --resource-group "$RG" \
    --query "properties.template.containers[].image" -o tsv)" ||
    die "Could not read Container App $app"
  [ -n "$template" ] || die "No images returned for Container App $app"
  check "Container App $app (template)" "$template"

  # Zero-weight revisions are ignored: failed ones stay active but serve nothing.
  serving="$(az containerapp revision list --name "$app" --resource-group "$RG" \
    --query "[?properties.trafficWeight > \`0\`].properties.template.containers[].image" -o tsv)" ||
    die "Could not list revisions of Container App $app"
  check "Container App $app (revision serving traffic)" "$serving"
done

for job in $jobs; do
  images="$(az containerapp job show --name "$job" --resource-group "$RG" \
    --query "properties.template.containers[].image" -o tsv)" ||
    die "Could not read Container App Job $job"
  [ -n "$images" ] || die "No images returned for Container App Job $job"
  check "Container App Job $job" "$images"
done

[ "$bad" -eq 0 ] && echo "Verified: no placeholder images in $RG"
exit "$bad"
