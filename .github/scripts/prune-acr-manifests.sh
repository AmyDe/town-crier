#!/usr/bin/env bash
# Prunes old manifests of one ACR repository. Keeps the newest KEEP_RELEASE
# manifests tagged release-*, the newest KEEP_DEV other tagged manifests, every
# manifest that a kept image index references, and the newest KEEP_UNTAGGED
# untagged manifests. Deletes nothing if a kept index cannot be read.
# Env: REGISTRY IMAGE_NAME; optional KEEP_RELEASE KEEP_DEV KEEP_UNTAGGED.
set -euo pipefail

: "${REGISTRY:?}" "${IMAGE_NAME:?}"
KEEP_RELEASE="${KEEP_RELEASE:-15}"
KEEP_DEV="${KEEP_DEV:-10}"
# A push uploads child manifests before the index that references them.
KEEP_UNTAGGED="${KEEP_UNTAGGED:-10}"

MANIFESTS="$(az acr manifest list-metadata --registry "$REGISTRY" --name "$IMAGE_NAME" -o json)"

PLAN="$(jq \
  --argjson kr "$KEEP_RELEASE" --argjson kd "$KEEP_DEV" --argjson ku "$KEEP_UNTAGGED" '
    def newest: sort_by(.createdTime) | reverse;
    def tagged: (.tags // []) | length > 0;
    def is_release: (.tags // []) | any(startswith("release-"));
    ([.[] | select(is_release)] | newest) as $release
    | ([.[] | select(tagged and (is_release | not))] | newest) as $dev
    | ([.[] | select(tagged | not)] | newest) as $untagged
    | {
        kept: ($release[:$kr] + $dev[:$kd] | map(.digest)),
        stale: ($release[$kr:] + $dev[$kd:] | map(.digest)),
        untagged: ($untagged[$ku:] | map(.digest))
      }' <<< "$MANIFESTS")"

REFERENCED=""
if [ "$(jq '.untagged | length' <<< "$PLAN")" -gt 0 ]; then
  while IFS= read -r digest; do
    [ -n "$digest" ] || continue
    if ! manifest="$(az acr manifest show --registry "$REGISTRY" --name "${IMAGE_NAME}@${digest}" -o json)" \
      || ! children="$(jq -er 'if type == "object" then [.manifests[]?.digest] | join("\n") else error("not a manifest") end' <<< "$manifest")"; then
      echo "::error::Cannot read ${IMAGE_NAME}@${digest}, so nothing was pruned"
      exit 1
    fi
    REFERENCED+="${children}"$'\n'
  done < <(jq -r '.kept[]' <<< "$PLAN")
fi

DELETE="$(jq -r --arg refs "$REFERENCED" '
  ($refs | split("\n")) as $keep
  | (.stale + (.untagged - $keep))[]' <<< "$PLAN")"

if [ -z "$DELETE" ]; then
  echo "Nothing to prune"
  exit 0
fi

while IFS= read -r digest; do
  echo "Deleting ${IMAGE_NAME}@${digest}"
  az acr manifest delete --registry "$REGISTRY" --name "${IMAGE_NAME}@${digest}" --yes
done <<< "$DELETE"
