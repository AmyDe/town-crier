#!/usr/bin/env bash
# Tests scripts/codex-review.sh and .claude/require-codex-review.sh with a fake codex.
set -uo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
review="$root/scripts/codex-review.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unset CLAUDE_CODE_REMOTE
export GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com

mkdir "$tmp/bin"
cat >"$tmp/bin/codex" <<'FAKE'
#!/usr/bin/env bash
cat >"$FAKE_DIR/prompt"
echo "$*" >"$FAKE_DIR/args"
[ ! -f "$FAKE_DIR/advance" ] || git commit -q --allow-empty -m "landed during the review"
[ ! -f "$FAKE_DIR/fail" ] || { echo "usage limit reached" >&2; exit 1; }
while [ $# -gt 0 ]; do [ "$1" = "-o" ] && out=$2; shift; done
cp -f "$FAKE_DIR/answer" "$out"
FAKE
cat >"$tmp/bin/bd" <<'FAKE'
#!/usr/bin/env bash
if [ "$1" = dolt ]; then [ ! -f "$FAKE_DIR/offline" ] || exit 1; touch "$FAKE_DIR/synced"; exit; fi
[ -f "$FAKE_DIR/synced" ] && echo "bead text for $2"
FAKE
chmod +x "$tmp/bin/codex" "$tmp/bin/bd"
export PATH="$tmp/bin:$PATH" FAKE_DIR="$tmp"

pass='{"verdict":"pass","summary":"fine","findings":[],"standards_checked":[],"not_checked":[]}'
bad='{"verdict":"needs-work","summary":"broken","findings":[{"severity":"blocking","title":"loses rows","location":"a.go:1","failure_scenario":"x","suggestion":"y"}],"standards_checked":[],"not_checked":[]}'

git init -q -b main "$tmp/town-crier"
git -C "$tmp/town-crier" config receive.denyCurrentBranch ignore
git -C "$tmp/town-crier" commit -q --allow-empty -m init
git clone -q "$tmp/town-crier" "$tmp/repo"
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
# Every checkout counts as pushed unless UNPUSHED is set. The hook runs by the
# relative path that settings.json registers.
gate() {
  local out input checkout
  for checkout in "$tmp/repo" "$tmp/work"; do
    [ -n "${UNPUSHED:-}" ] || [ ! -d "$checkout" ] ||
      git -C "$checkout" update-ref "refs/remotes/origin/$(git -C "$checkout" branch --show-current)" HEAD
  done
  input=$(jq -n --arg c "$1" --arg d "${2:-$tmp/repo}" '{cwd:$d,tool_input:{command:$c}}')
  out=$(cd "$root" && .claude/require-codex-review.sh <<<"$input") || return 9
  [ -z "$out" ] && return 0
  jq -e '.hookSpecificOutput.permissionDecision == "deny"' <<<"$out" >/dev/null && return 1
  return 8
}
commit() { printf '%s\n' "$2" >"$1"; git add -A; git commit -q -m "$3"; }

git checkout -q -b docs
commit notes.md hello "docs: note"
expect 0 "a docs-only change needs no review" gate "gh pr create --fill"
expect 0 "the checkout named by cd is the one checked" gate "cd $tmp/repo && gh pr create --fill" /

here=$tmp/work
git clone -q "$tmp/town-crier" "$here"
cd "$here" || exit 1
git checkout -q -b work
commit a.go one "feat: a (tc-ab12.3)"
expect 1 "an unreviewed change is blocked" gate "gh pr create --fill" "$here"
expect 1 "cd to an unreviewed checkout is blocked" gate "cd '$here' && gh pr create --fill"
expect 1 "gh pr new is blocked" gate "gh pr new --fill" "$here"
expect 1 "gh options before pr are understood" gate "gh -R AmyDe/town-crier pr create --fill" "$here"
expect 1 "a leading variable is understood" gate "GH_DEBUG=1 gh pr create --fill" "$here"
expect 1 "env before gh is understood" gate "env GH_DEBUG=1 gh pr create --fill" "$here"
expect 1 "env options are understood" gate "env -u GH_REPO gh pr create --fill" "$here"
expect 1 "a conditional is understood" gate "if ! gh pr create --fill; then gh pr view; fi" "$here"
expect 1 "a line continuation is understood" gate $'gh pr \\\n  create --fill' "$here"
expect 0 "other gh commands are ignored" gate "gh pr view 1" "$here"
CLAUDE_CODE_REMOTE=true expect 0 "cloud sessions are exempt" gate "gh pr create --fill" "$here"
git config remote.origin.url https://example.com/other.git
expect 0 "other repositories are exempt" gate "gh pr create --fill" "$here"
expect 1 "-R town-crier from another repository is not exempt" gate "gh -R AmyDe/town-crier pr create --fill" "$here"
git config remote.origin.url "$tmp/town-crier"

echo "$bad" >"$tmp/answer"
expect 1 "blocking findings exit 1" "$review" branch --focus "row loss"
expect_text "findings are printed" "loses rows" "$tmp/out"
expect_text "bead text reaches codex" "bead text for tc-ab12.3" "$tmp/prompt"
expect_text "focus reaches codex" "row loss" "$tmp/prompt"
expect_text "codex runs read-only" "--sandbox read-only" "$tmp/args"
expect 1 "a failed review does not clear the gate" gate "gh pr create" "$here"

commit a.go two "fix: a (tc-ab12.3)"
echo "$pass" >"$tmp/answer"
expect 0 "a clean review exits 0" "$review" branch
expect_text "the earlier findings are sent back" "<previous_review>" "$tmp/prompt"
expect 0 "a pass clears the gate" gate "gh pr create" "$here"
expect 1 "a command before gh pr create is blocked" gate "git commit -am x && gh pr create --fill" "$here"
expect 1 "a second gh pr create is blocked" gate "gh pr create --fill && cd ../repo && gh pr create --fill" "$here"
expect 0 "a command after gh pr create is allowed" gate "gh pr create --fill | tail -1" "$here"
# shellcheck disable=SC2016
expect 1 "a captured gh pr create is blocked" gate 'url=$(gh pr create --fill)' "$here"
expect 0 "--head with the checked-out branch is allowed" gate "gh pr create --head work" "$here"
expect 1 "--head with another branch is blocked" gate "gh pr create --head docs" "$here"
expect 1 "--base other than main is blocked" gate "gh pr create --base docs" "$here"
git update-ref refs/remotes/origin/work HEAD~1
UNPUSHED=1 expect 1 "a remote branch at another commit is blocked" gate "gh pr create" "$here"
git update-ref -d refs/remotes/origin/work
UNPUSHED=1 expect 1 "an unpushed branch is blocked" gate "gh pr create --head work" "$here"
git commit -q --amend -m "fix: reworded"
expect 0 "a reworded commit stays cleared" gate "gh pr create" "$here"
commit a.go three "feat: more (tc-ab12.3)"
expect 1 "a new change is blocked again" gate "gh pr create" "$here"

touch "$tmp/advance"
expect 3 "a commit during the review discards the result" "$review" branch
expect 1 "a discarded result does not clear the gate" gate "gh pr create" "$here"
rm -f "$tmp/advance"

touch "$tmp/offline"
expect 3 "stale bead text stops the review" "$review" branch
rm -f "$tmp/offline"

touch "$tmp/fail"
expect 3 "a codex failure exits 3" "$review" branch
expect 1 "a codex failure does not clear the gate" gate "gh pr create" "$here"
expect 2 "a waiver needs a reason" "$review" waive "no"
expect 0 "a waiver is recorded" "$review" waive "Codex is at its weekly usage limit"
expect 0 "a waiver clears the gate" gate "gh pr create" "$here"
rm -f "$tmp/fail"

main=$(git rev-parse origin/main)
git update-ref -d refs/remotes/origin/main
expect 1 "a missing base is blocked" gate "gh pr create" "$here"
git update-ref refs/remotes/origin/main "$main"

echo dirty >>a.go
expect 2 "uncommitted work is refused" "$review" branch
git checkout -q a.go
echo "my plan" >"$tmp/plan"
expect 0 "a plan can be reviewed" "$review" plan "$tmp/plan"
expect_text "plan text reaches codex" "my plan" "$tmp/prompt"

git checkout -q -b blocks main
printf '%s\n' a b c v1 d e f a b c v1 d e f >ci.yml
git add -A
git commit -q -m base
git push -q origin blocks:main
git fetch -q
git checkout -q -b first
sed -i.bak '4s/1/2/' ci.yml && rm -f ci.yml.bak
git commit -qam first
"$review" branch >/dev/null
expect 0 "the reviewed block is cleared" gate "gh pr create" "$here"
git checkout -q -b second blocks
sed -i.bak '11s/1/2/' ci.yml && rm -f ci.yml.bak
git commit -qam second
expect 1 "the same edit in another block is not cleared" gate "gh pr create" "$here"
git checkout -q -b moved blocks
mkdir docs
git mv ci.yml docs/ci.yml
git commit -qm move
expect 1 "code moved into docs/ needs a review" gate "gh pr create" "$here"

standards() {
  local want=$1 file reports
  shift
  git checkout -q -B standards blocks
  for file in "$@"; do mkdir -p "$(dirname "$file")"; echo x >"$file"; done
  git add -A
  git commit -q -m "feat: standards"
  # shellcheck disable=SC2086  # one word for each standard
  reports=$(printf '%s\n' $want | jq -Rn '[inputs | select(. != "") | {standard: ., summary: "checked"}]')
  jq --argjson r "$reports" '.standards_checked = $r' <<<"$pass" >"$tmp/answer"
  expect 0 "a change to $* is reviewed" "$review" branch
  if [ "$(grep -oE '^<coding_standard name="[^"]+"' "$tmp/prompt" | cut -d'"' -f2 | sort -u | xargs)" = "$want" ]; then
    echo "ok   $* loads: ${want:-nothing}"
  else
    echo "FAIL $* does not load exactly: ${want:-nothing}"; failures=$((failures + 1))
  fi
}
standards "go-coding-standards" api-go/internal/x/x.go
expect_text "the references are sent too" 'file="references/testing-and-integration.md"' "$tmp/prompt"
standards "go-coding-standards" cli/x.go
standards "go-coding-standards" infra/x.go
standards "design-language go-coding-standards" api-go/internal/sharepage/templates/x.gohtml
standards "ios-coding-standards" mobile/ios/packages/town-crier-domain/Sources/X.swift
standards "design-language ios-coding-standards" mobile/ios/packages/town-crier-presentation/Sources/Features/X.swift
standards "android-coding-standards" mobile/android/data/src/main/kotlin/X.kt
standards "android-coding-standards design-language" mobile/android/presentation/src/main/kotlin/X.kt
standards "react-coding-standards" web/src/features/X/__tests__/X.test.tsx
standards "design-language react-coding-standards" web/src/features/X/X.tsx
standards "go-coding-standards react-coding-standards" api-go/x.go web/src/x.ts
expect_text "checked standards are printed" "react-coding-standards: checked" "$tmp/out"
standards "design-language react-coding-standards" web/src/features/Map/markerIcons.ts
standards "design-language react-coding-standards" web/src/hooks/useTheme.ts
standards "design-language react-coding-standards" web/src/Café.tsx
standards "design-language react-coding-standards" 'web/src/A"B.tsx'
standards "design-language react-coding-standards" web/public/site.webmanifest
standards "design-language react-coding-standards" web/index.html
standards "design-language go-coding-standards" api-go/internal/seopage/qr.go
standards "design-language go-coding-standards" scripts/design-tokens/generate.mjs api-go/internal/designtokens/tokens_gen.go
standards "go-coding-standards" api-go/internal/sharepage/clickstore_postgres.go
standards "design-language go-coding-standards" api-go/internal/digest/email.go
standards "go-coding-standards" api-go/internal/digest/email_test.go
standards "design-language" design/tokens.json
standards "" scripts/x.sh

git checkout -q -B unreported blocks
mkdir -p api-go && commit api-go/y.go one "feat: y"
echo "$pass" >"$tmp/answer"
expect 3 "a review that skips a standard is rejected" "$review" branch
expect_text "the skipped standard is named" "did not report on go-coding-standards" "$tmp/out"
expect 1 "a rejected review does not clear the gate" gate "gh pr create" "$here"
jq '.standards_checked = [{standard: "go-coding-standards", summary: " "}]' <<<"$pass" >"$tmp/answer"
expect 3 "a blank report on a standard is rejected" "$review" branch
jq '.standards_checked = [{standard: "go-coding-standards", summary: "read it"}]' <<<"$pass" >"$tmp/answer"
expect 0 "a report on every standard is accepted" "$review" branch
expect 0 "a pass with every standard clears the gate" gate "gh pr create" "$here"
for record in .git/codex-review/*.json; do
  jq 'del(.review.standards_checked)' "$record" >"$tmp/record" && cp -f "$tmp/record" "$record"
done
expect 1 "an older pass without standards does not clear the gate" gate "gh pr create" "$here"
expect 0 "a waiver without standards is recorded" "$review" waive "Codex is at its weekly usage limit"
expect 0 "a waiver without standards clears the gate" gate "gh pr create" "$here"

git checkout -q -B halfreported blocks
mkdir -p web/src && commit web/src/Y.tsx one "feat: y"
jq '.standards_checked = [{standard: "react-coding-standards", summary: "read it"}]' <<<"$pass" >"$tmp/answer"
expect 3 "a review that reports on one of two standards is rejected" "$review" branch
expect_text "only the skipped standard is named" "did not report on design-language," "$tmp/out"

expect 0 "codex finds the repository skills" test -f "$root/.agents/skills/go-coding-standards/SKILL.md"
for skill in "$root"/.claude/skills/*/; do
  grep -q '^disable-model-invocation: true' "$skill/SKILL.md" || continue
  expect 0 "codex cannot start $(basename "$skill") by itself" grep -qs 'allow_implicit_invocation: false' "$skill/agents/openai.yaml"
done

[ "$failures" = 0 ] || { echo "$failures failed"; exit 1; }
