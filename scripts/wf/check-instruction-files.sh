#!/usr/bin/env bash
# SessionStart hook: warn when a stray CLAUDE.md switches AGENTS.md off.
#
# Claude Code ignores every AGENTS.md when one of these files exists in the
# working directory or any directory above it, and it gives no message. A worktree
# sits below the main checkout, so an old file there is enough.
set -euo pipefail

dir=$(cd "${1:-.}" && pwd)
found=()
while :; do
  for name in CLAUDE.md CLAUDE.local.md .claude/CLAUDE.md; do
    # ~/.claude/CLAUDE.md is the user's own file, which loads alongside AGENTS.md.
    if [ "$dir/$name" != "$HOME/.claude/CLAUDE.md" ] && [ -e "$dir/$name" ]; then found+=("${dir%/}/$name"); fi
  done
  [ "$dir" != / ] || break
  dir=$(dirname "$dir")
done
[ ${#found[@]} -gt 0 ] || exit 0

echo "WARNING: the repository rules in AGENTS.md did NOT load in this session, because Claude Code ignores AGENTS.md when it finds:"
printf '  %s\n' "${found[@]}"
echo "Read AGENTS.md now, before anything else, and tell the user. To fix it: if the file is in an outdated checkout of this repository, update that checkout to origin/main. Otherwise move its content to AGENTS.md and delete it."
