#!/bin/bash
# PreToolUse hook: block `gh pr create` until scripts/codex-review.sh has cleared
# the branch's current diff. Cloud sessions are exempt: they have no Codex sign-in.
[ "${CLAUDE_CODE_REMOTE:-}" = "true" ] && exit 0

input=$(cat)
cmd=$(jq -r '.tool_input.command // empty' <<<"$input")
grep -qE '(^|[;&|(])[[:space:]]*([A-Za-z_]+=[^[:space:]]*[[:space:]]+)*gh[[:space:]]+pr[[:space:]]+create([[:space:]]|$)' <<<"$cmd" || exit 0

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
dir=$(jq -r '.cwd // empty' <<<"$input")
before=${cmd%%gh pr create*}
if [[ "$before" =~ (^|[\;\&\|[:space:]])cd[[:space:]]+[\"\']?([^\"\'\;\&\|]+) ]]; then
  target=${BASH_REMATCH[2]%"${BASH_REMATCH[2]##*[![:space:]]}"}
  case "$target" in
    /*) dir=$target ;;
    *) dir="$dir/$target" ;;
  esac
fi
ref=HEAD
if [[ "$cmd" =~ (--head|-H)[=[:space:]]+[\"\']?([^\"\'[:space:]]+) ]]; then ref=${BASH_REMATCH[2]#*:}; fi

why=$(cd "${dir:-.}" 2>&1 && "$root/scripts/codex-review.sh" check "$ref" 2>&1) && exit 0

jq -n --arg why "$why" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny",
  permissionDecisionReason: ("Codex review gate: " + $why + ".\n\nFrom the branch worktree, with everything committed:\n  scripts/codex-review.sh branch        (takes minutes: use run_in_background)\nFix blocking findings, commit, and run it again until it passes.\n\nIf a finding is wrong, or Codex is at its usage limit:\n  scripts/codex-review.sh waive \"<reason>\"\nand put the waiver line it prints in the PR body.")}}'
