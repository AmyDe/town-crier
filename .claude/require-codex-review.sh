#!/bin/bash
# PreToolUse hook: block `gh pr create` until scripts/codex-review.sh has cleared
# the branch's current diff. Cloud sessions are exempt: they have no Codex sign-in.
#
# This stops a session that forgets the review. It is not a security boundary:
# it matches raw shell text, and a command written to evade it will succeed.
[ "${CLAUDE_CODE_REMOTE:-}" = "true" ] && exit 0

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
input=$(cat)
cmd=$(jq -r '.tool_input.command // empty' <<<"$input")
cmd=${cmd//$'\\\n'/ }
dir=$(jq -r '.cwd // empty' <<<"$input")

create='(env[[:space:]]([^;&|]*[[:space:]])?)?([A-Za-z_]+=[^[:space:]]*[[:space:]]+)*([^[:space:];&|()]*/)?gh([[:space:]]+(-R|--repo)[=[:space:]]*[^[:space:]]+)*[[:space:]]+pr[[:space:]]+(create|new)([[:space:]]|$)'
anywhere="(^|[;&|(!]|(^|[[:space:]])(if|then|else|do|while|until|time|command|exec)[[:space:]])[[:space:]]*$create"
grep -qE "$anywhere" <<<"$cmd" || exit 0

deny() {
  jq -n --arg why "$1" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny",
    permissionDecisionReason: ("Codex review gate: " + $why)}}'
  exit 0
}

standalone="^[[:space:]]*(cd[[:space:]]+(\"[^\"]+\"|'[^']+'|[^[:space:];&|\"']+)[[:space:]]*&&[[:space:]]*)?$create"
[[ "$cmd" =~ $standalone ]] ||
  deny "run gh pr create in its own Bash call, with at most 'cd <worktree> &&' before it. Earlier commands can change what the PR contains after this check."
target=${BASH_REMATCH[2]}
! grep -qE "$anywhere" <<<"${cmd#"${BASH_REMATCH[0]}"}" ||
  deny "open one PR in each Bash call."
target=${target#[\"\']}
target=${target%[\"\']}
case "$target" in
  "") ;;
  /*) dir=$target ;;
  "~"*) dir=$HOME${target#"~"} ;;
  *) dir="$dir/$target" ;;
esac
cd "${dir:-.}" 2>/dev/null || deny "cannot enter '$dir'."

case "$(git config remote.origin.url 2>/dev/null) $cmd" in
  " "* | *town-crier*) ;;
  *) exit 0 ;;
esac

branch=$(git symbolic-ref --quiet --short HEAD) || deny "not on a branch."
flags() { grep -oE "(^|[[:space:]])($1)[=[:space:]]*[\"']?[^\"'[:space:]]+" <<<"$cmd" | sed -E "s/^[[:space:]]*($1)[=[:space:]]*[\"']?//"; }
while IFS= read -r head; do
  [ -z "$head" ] || [ "$head" = "$branch" ] ||
    deny "--head '$head' is not the checked-out branch '$branch'. Run this from that branch's worktree. If the text is from the PR body, use --body-file."
done < <(flags '--head|-H')
while IFS= read -r base; do
  [ -z "$base" ] || [ "$base" = main ] ||
    deny "the review compares with main, not '$base'. If the text is from the PR body, use --body-file."
done < <(flags '--base|-B')

remote=$(git rev-parse --verify --quiet "refs/remotes/origin/$branch")
[ "$remote" = "$(git rev-parse HEAD)" ] ||
  deny "origin/$branch is not the same commit as the local HEAD. Push first."

why=$("$root/scripts/codex-review.sh" check 2>&1) && exit 0
deny "$why.

From the branch worktree, with everything committed:
  scripts/codex-review.sh branch        (takes minutes: use run_in_background)
Fix blocking findings, commit, and run it again until it passes.

If a finding is wrong, or Codex is at its usage limit:
  scripts/codex-review.sh waive \"<reason>\"
and put the waiver line it prints in the PR body."
