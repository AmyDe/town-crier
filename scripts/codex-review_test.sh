#!/usr/bin/env bash
# Tests scripts/codex-review.sh and .claude/require-codex-review.sh with a fake codex.
set -uo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
review="$root/scripts/codex-review.sh"
hook="$root/.claude/require-codex-review.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unset CLAUDE_CODE_REMOTE
export GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com

mkdir "$tmp/bin"
cat >"$tmp/bin/codex" <<'FAKE'
#!/usr/bin/env bash
cat >"$FAKE_DIR/prompt"
echo "$*" >"$FAKE_DIR/args"
[ ! -f "$FAKE_DIR/fail" ] || { echo "usage limit reached" >&2; exit 1; }
while [ $# -gt 0 ]; do [ "$1" = "-o" ] && out=$2; shift; done
cp "$FAKE_DIR/answer" "$out"
FAKE
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\necho "bead text for $2"\n' >"$tmp/bin/bd"
chmod +x "$tmp/bin/codex" "$tmp/bin/bd"
export PATH="$tmp/bin:$PATH" FAKE_DIR="$tmp"

pass='{"verdict":"pass","summary":"fine","findings":[],"not_checked":[]}'
bad='{"verdict":"needs-work","summary":"broken","findings":[{"severity":"blocking","title":"loses rows","location":"a.go:1","failure_scenario":"x","suggestion":"y"}],"not_checked":[]}'

git init -q -b main "$tmp/origin"
git -C "$tmp/origin" commit -q --allow-empty -m init
git clone -q "$tmp/origin" "$tmp/repo"
cd "$tmp/repo" || exit 1

failures=0
expect() {
  local want=$1 name=$2 got=0
  shift 2
  "$@" >"$tmp/out" 2>&1 || got=$?
  if [ "$got" = "$want" ]; then echo "ok   $name"; else
    echo "FAIL $name: want exit $want, got $got"; sed 's/^/     /' "$tmp/out"; failures=$((failures + 1))
  fi
}
expect_text() {
  if grep -qF -- "$2" "$3"; then echo "ok   $1"; else echo "FAIL $1: '$2' not in $3"; failures=$((failures + 1)); fi
}
gate() {
  local out
  out=$(jq -n --arg c "$1" --arg d "${2:-$tmp/repo}" '{cwd:$d,tool_input:{command:$c}}' | "$hook") || return 9
  [ -z "$out" ] && return 0
  jq -e '.hookSpecificOutput.permissionDecision == "deny"' <<<"$out" >/dev/null && return 1
  return 8
}
commit() { printf '%s\n' "$2" >"$1"; git add -A; git commit -q -m "$3"; }

git checkout -q -b docs
commit notes.md hello "docs: note"
expect 0 "a docs-only change needs no review" gate "gh pr create --fill"

git checkout -q -b work main
commit a.go one "feat: a (tc-ab12.3)"
expect 1 "an unreviewed change is blocked" gate "gh pr create --fill"
expect 1 "a chained command is blocked" gate "git push -u origin work && gh pr create --fill"
expect 1 "cd to the worktree is followed" gate "cd $tmp/repo && gh pr create --fill" /
expect 1 "--head selects the branch" gate "gh pr create --head work" "$tmp/origin/../repo"
expect 0 "other gh commands are ignored" gate "gh pr view 1"
expect 0 "cloud sessions are exempt" env CLAUDE_CODE_REMOTE=true "$hook"

echo "$bad" >"$tmp/answer"
expect 1 "blocking findings exit 1" "$review" branch --focus "row loss"
expect_text "findings are printed" "loses rows" "$tmp/out"
expect_text "bead text reaches codex" "bead text for tc-ab12.3" "$tmp/prompt"
expect_text "focus reaches codex" "row loss" "$tmp/prompt"
expect_text "codex runs read-only" "--sandbox read-only" "$tmp/args"
expect 1 "a failed review does not clear the gate" gate "gh pr create"

commit a.go two "fix: a (tc-ab12.3)"
echo "$pass" >"$tmp/answer"
expect 0 "a clean review exits 0" "$review" branch
expect_text "the earlier findings are sent back" "<previous_review>" "$tmp/prompt"
expect 0 "a pass clears the gate" gate "gh pr create"
git commit -q --amend -m "fix: reworded"
expect 0 "a reworded commit stays cleared" gate "gh pr create"
commit a.go three "feat: more"
expect 1 "a new change is blocked again" gate "gh pr create"

touch "$tmp/fail"
expect 3 "a codex failure exits 3" "$review" branch
expect 1 "a codex failure does not clear the gate" gate "gh pr create"
expect 2 "a waiver needs a reason" "$review" waive "no"
expect 0 "a waiver is recorded" "$review" waive "Codex is at its weekly usage limit"
expect 0 "a waiver clears the gate" gate "gh pr create"
rm "$tmp/fail"

echo dirty >>a.go
expect 2 "uncommitted work is refused" "$review" branch
git checkout -q a.go
echo "my plan" >"$tmp/plan"
expect 0 "a plan can be reviewed" "$review" plan "$tmp/plan"
expect_text "plan text reaches codex" "my plan" "$tmp/prompt"

[ "$failures" = 0 ] || { echo "$failures failed"; exit 1; }
