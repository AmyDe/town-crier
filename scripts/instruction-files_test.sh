#!/usr/bin/env bash
# Tests that AGENTS.md is the only instruction file and that every agent can read all of it.
set -uo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
check="$root/scripts/wf/check-instruction-files.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp/home"
failures=0
expect() {
  local name=$1
  shift
  if "$@"; then echo "ok   $name"; else echo "FAIL $name"; failures=$((failures + 1)); fi
}
lacks() { ! grep -qF -- "$1" <<<"$2"; }
has() { grep -qF -- "$1" <<<"$2"; }

strays() { git -C "$1" ls-files -- ':(glob)**/CLAUDE.md' ':(glob)**/CLAUDE.local.md'; }
found=$(strays "$root")
expect "no CLAUDE.md is tracked: it switches AGENTS.md off. Put the text in AGENTS.md. ${found}" test -z "$found"
size=$(wc -c <"$root/AGENTS.md")
expect "AGENTS.md is $((size)) bytes. Codex cuts it at 32768 (project_doc_max_bytes)" test "$size" -le 32768
expect "AGENTS.md has no block added by bd. Delete it, and pass --skip-agents to bd" \
  lacks 'BEGIN BEADS INTEGRATION' "$(cat "$root/AGENTS.md")"

repo="$HOME/Dev/repo"
work="$repo/.claude/worktrees/w"
mkdir -p "$work" "$HOME/.claude"
touch "$HOME/.claude/CLAUDE.md" "$repo/AGENTS.md" "$work/AGENTS.md"
expect "silent when only AGENTS.md and the user's own file exist" test -z "$("$check" "$work")"
touch "$work/CLAUDE.md"
expect "accepts a relative directory" has "  $work/CLAUDE.md" "$(cd "$work" && "$check" .)"
rm -f "$work/CLAUDE.md"
for file in "$work/CLAUDE.md" "$repo/CLAUDE.md" "$repo/CLAUDE.local.md" "$repo/.claude/CLAUDE.md"; do
  touch "$file"
  expect "warns about ${file#"$HOME"/}" has "  $file" "$("$check" "$work")"
  rm -f "$file"
done

git init -q "$tmp/tracked"
for file in CLAUDE.md CLAUDE.local.md .claude/CLAUDE.md web/CLAUDE.md 'docs/Café "x"/CLAUDE.md'; do
  mkdir -p "$(dirname "$tmp/tracked/$file")"
  touch "$tmp/tracked/$file"
  git -C "$tmp/tracked" add -A
  expect "finds a tracked $file" test -n "$(strays "$tmp/tracked")"
  git -C "$tmp/tracked" rm -qf -- "$file"
done

[ "$failures" = 0 ] || { echo "$failures failed"; exit 1; }
