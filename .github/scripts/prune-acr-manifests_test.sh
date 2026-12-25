#!/usr/bin/env bash
# Tests prune-acr-manifests.sh with a stubbed `az`.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/prune-acr-manifests.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

cat > "$WORK/bin/az" <<'STUB'
#!/usr/bin/env bash
name=""
for ((i = 1; i <= $#; i++)); do
  if [ "${!i}" = "--name" ]; then j=$((i + 1)); name="${!j}"; fi
done
digest="${name#*@}"
case "$*" in
  *"manifest list-metadata"*) cat "$WORK/list.json" ;;
  *"manifest show"*)
    if [ "$digest" = "${FAKE_UNREADABLE:-}" ]; then exit 1; fi
    jq --arg d "$digest" '{manifests: [(.[$d] // [])[] | {digest: .}]}' "$WORK/refs.json" ;;
  *"manifest delete"*) echo "$digest" >> "$WORK/deleted" ;;
esac
STUB
chmod +x "$WORK/bin/az"

cat > "$WORK/list.json" <<'JSON'
[
  {"digest": "dev-new",       "createdTime": "2026-01-09", "tags": ["sha3", "latest"]},
  {"digest": "dev-new-child", "createdTime": "2026-01-08", "tags": null},
  {"digest": "dev-old",       "createdTime": "2026-01-07", "tags": ["sha2"]},
  {"digest": "dev-old-child", "createdTime": "2026-01-06"},
  {"digest": "rel-new",       "createdTime": "2026-01-05", "tags": ["sha1", "release-v2"]},
  {"digest": "rel-new-child", "createdTime": "2026-01-04", "tags": []},
  {"digest": "rel-old",       "createdTime": "2026-01-03", "tags": ["release-v1"]},
  {"digest": "rel-old-child", "createdTime": "2026-01-02"}
]
JSON
cat > "$WORK/refs.json" <<'JSON'
{"dev-new": ["dev-new-child"], "dev-old": ["dev-old-child"], "rel-new": ["rel-new-child"], "rel-old": ["rel-old-child"]}
JSON

fail=0
check() {
  if [ "$2" != "$3" ]; then echo "FAIL: $1 (got '$2', want '$3')"; fail=1; else echo "ok: $1"; fi
}
run() {
  : > "$WORK/deleted"
  env WORK="$WORK" PATH="$WORK/bin:$PATH" REGISTRY=reg IMAGE_NAME=app "$@" bash "$SCRIPT" > "$WORK/out" 2>&1
}
deleted() { sort "$WORK/deleted" | paste -sd, -; }

run KEEP_RELEASE=1 KEEP_DEV=1 KEEP_UNTAGGED=0; rc=$?
check "keeps children of kept indexes: exit" "$rc" 0
check "keeps children of kept indexes: deleted" "$(deleted)" "dev-old,dev-old-child,rel-old,rel-old-child"

run KEEP_RELEASE=2 KEEP_DEV=1 KEEP_UNTAGGED=0; rc=$?
check "dev churn never removes release children" "$(deleted)" "dev-old,dev-old-child"

run KEEP_RELEASE=1 KEEP_DEV=1 KEEP_UNTAGGED=2; rc=$?
check "newest untagged manifests are kept" "$(deleted)" "dev-old,rel-old,rel-old-child"

run KEEP_RELEASE=1 KEEP_DEV=1 KEEP_UNTAGGED=0 FAKE_UNREADABLE=rel-new; rc=$?
check "unreadable index: exit" "$rc" 1
check "unreadable index: deletes nothing" "$(deleted)" ""

run; rc=$?
check "within the default windows: exit" "$rc" 0
check "within the default windows: deletes nothing" "$(deleted)" ""

exit "$fail"
