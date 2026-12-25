#!/usr/bin/env bash
# Tests ios-release-notes.sh against a scratch repo.
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
IOS="$HERE/ios-release-notes.sh"
STOCK="Bug fixes and performance improvements."
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
git -c init.defaultBranch=main init -q "$WORK/repo"
cd "$WORK/repo" || exit 1

n=0
# commit <dirs> <message>: one commit that adds a file to each listed directory.
commit() {
  local dir
  n=$((n + 1))
  for dir in $1; do
    mkdir -p "$dir"
    echo "$n" > "$dir/f$n"
  done
  git add -A
  git commit -q --allow-empty -m "$2"
}
# start: tags the current head, so that the next notes hold only later commits.
start() { git tag -f base > /dev/null; }

fail=0
check() {
  if [ "$2" != "$3" ]; then printf 'FAIL: %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fail=1; else echo "ok: $1"; fi
}
ios() { bash "$IOS" base HEAD; }

commit . "chore: initial"

start
commit mobile/android $'feat: a\n\nRelease-Note: An Android note.'
check "an Android-only trailer is ignored" "$(ios)" "$STOCK"

start
commit "mobile/android api-go" $'feat: a\n\nRelease-Note: An Android and API note.'
check "a trailer on Android and API changes is ignored" "$(ios)" "$STOCK"

start
commit "mobile/android mobile/ios" $'feat: a\n\nRelease-Note: A note for both stores.'
check "a trailer on Android and iOS changes counts" "$(ios)" "- A note for both stores."

start
commit api-go $'feat: a\n\nRelease-Note: An API only note.'
commit mobile/ios $'feat: b\n\nRelease-Note: An iPhone note.'
commit . $'feat: c\n\nRelease-Note: A note on an empty commit.'
check "every other trailer counts" "$(ios)" \
  $'- A note on an empty commit.\n- An iPhone note.\n- An API only note.'

start
commit api-go $'feat: a\n\nRelease-Note: A kept note that the squash merge\nwrapped onto two lines.'
commit mobile/android $'feat: b\n\nRelease-Note: A dropped note that the squash merge\nwrapped onto two lines.'
commit api-go $'feat: c\n\nRelease-Note: A newer note.'
check "a skipped commit leaves its neighbours whole" "$(ios)" \
  $'- A newer note.\n- A kept note that the squash merge wrapped onto two lines.'

start
commit mobile/android "feat(android): trade filters"
commit mobile/ios "feat(ios): iPhone widget (tc-abcd) (#12)"
commit mobile/android $'fix: b\n\nRelease-Note: An Android note.'
check "subjects come from mobile/ios commits" "$(ios)" "- iPhone widget"

start
commit api-go "ci(api): older change"
# git commit ends each message with a newline; a squash merge on GitHub does not.
git update-ref HEAD "$(printf 'tree %s\nparent %s\nauthor t <t@example.com> 0 +0000\ncommitter t <t@example.com> 0 +0000\n\nfeat: a\n\nRelease-Note: A last line without a newline.' \
  "$(git rev-parse 'HEAD^{tree}')" "$(git rev-parse HEAD)" \
  | git hash-object -t commit -w --stdin)"
commit mobile/ios "chore: newer change"
check "a trailer stops at the end of its commit" "$(ios)" "- A last line without a newline."

check "an empty previous tag takes the whole history without Android-only trailers" \
  "$(bash "$IOS" "" HEAD | grep -cE 'Android note\.|Android and API|dropped note')" "0"

exit "$fail"
