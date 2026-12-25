#!/usr/bin/env bash
# Tests android-release-notes.sh and ios-release-notes.sh against a scratch repo.
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ANDROID="$HERE/android-release-notes.sh"
IOS="$HERE/ios-release-notes.sh"
STOCK="Bug fixes and performance improvements."
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
git -c init.defaultBranch=main init -q "$WORK/repo"
cd "$WORK/repo" || exit 1

n=0
# commit <dir> <message>
commit() {
  n=$((n + 1))
  mkdir -p "$1"
  echo "$n" > "$1/f$n"
  git add -A
  git commit -q -m "$2"
}
# start: tags the current head, so that the next notes hold only later commits.
start() { git tag -f base > /dev/null; }

fail=0
check() {
  if [ "$2" != "$3" ]; then printf 'FAIL: %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fail=1; else echo "ok: $1"; fi
}
android() { bash "$ANDROID" base HEAD; }
# Characters as Play counts them, without the final newline.
chars() { LC_ALL=C tr -d '\200-\277\n' | wc -c | tr -d ' '; }

commit . "chore: initial"

start
commit mobile/android $'feat: a (#1)\n\nRelease-Note: Saved applications now sync.'
commit mobile/ios $'feat: b\n\nRelease-Note: The iPhone widget is back.'
commit api-go $'feat: c\n\nRelease-Note: An API only note.'
check "android: only trailers from commits that touch mobile/android" \
  "$(android)" "- Saved applications now sync."
check "ios: trailers from any commit, as before" \
  "$(bash "$IOS" base HEAD | sort)" $'- An API only note.\n- Saved applications now sync.\n- The iPhone widget is back.'

start
commit mobile/android $'feat: wrapped\n\nRelease-Note: A long note that the squash merge\nwrapped onto two lines.\n\nCo-Authored-By: someone'
check "android: a wrapped trailer is joined" \
  "$(android)" "- A long note that the squash merge wrapped onto two lines."

start
commit mobile/android "feat(android): trade filters (tc-1b2qc.3) (#1605)"
commit mobile/android "fix: map crash on rotate (tc-abcd)"
commit mobile/android "refactor(android): split the graph"
commit mobile/android "chore: version bump"
commit mobile/android "Android tidy up without a type"
commit web "feat(web): not an android change"
check "android: cleaned feat and fix subjects only" \
  "$(android)" $'- Map crash on rotate\n- Trade filters'

start
commit mobile/ios "feat(ios): iPhone only"
check "android: stock line when nothing qualifies" "$(android)" "$STOCK"

# 40 characters per line with the bullet, 80 bytes of them two-byte characters.
start
wide="$(printf 'é%.0s' {1..36})"
for i in {10..30}; do commit mobile/android "fix: $wide$i"; done
out="$(android)"
check "android: the cap counts characters, not bytes" "$(echo "$out" | wc -l | tr -d ' ')" "12"
check "android: within 500 characters" "$([ "$(echo "$out" | chars)" -le 500 ] && echo yes)" "yes"
check "android: every line is whole" "$(echo "$out" | grep -cvxE -- "- (é){36}[0-9]{2}")" "0"

# Lines of 99 characters: five and their newlines make 499.
start
for i in 1 2 3 4 5 6; do commit mobile/android "fix: $i$(printf 'x%.0s' {1..96})"; done
check "android: newlines count towards the cap" "$(bash "$ANDROID" base HEAD | wc -c | tr -d ' ')" "500"

start
commit mobile/android "fix: short note"
commit mobile/android "fix: $(printf 'word %.0s' {1..120})end"
check "android: an oversized line is left out, not cut" "$(android)" "- Short note"

start
commit mobile/android "fix: $(printf 'word %.0s' {1..120})end"
check "android: stock line when no line fits" "$(android)" "$STOCK"

check "android: an empty previous tag takes the whole history" \
  "$([ -n "$(bash "$ANDROID" "" HEAD)" ] && echo yes)" "yes"

exit "$fail"
