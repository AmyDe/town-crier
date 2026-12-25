#!/usr/bin/env bash
# Generate the user-facing Android release notes for Google Play.
#
# Usage: android-release-notes.sh <previous-tag> <current-ref>
#   <previous-tag> may be empty: the range is then the whole history.
#
# Prints at most 500 characters (Play's limit) to stdout. The sources are
# `Release-Note:` trailers of commits that touch mobile/android/, then the
# feat/fix subjects of the other mobile/android/ commits, then a stock line.
# Unlike iOS, a trailer on a commit outside mobile/android/ is ignored, so an
# iOS-only note never reaches Play.

set -euo pipefail

PREV="${1:-}"
CURRENT="${2:-HEAD}"

# shellcheck source=lib/release-notes.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib/release-notes.sh"

RANGE="$(release_range "$PREV" "$CURRENT")"
STOCK="Bug fixes and performance improvements."
LIMIT=500

# Counts bytes that are not UTF-8 continuation bytes, so the result does not
# depend on the runner's locale.
char_count() {
  printf '%s' "$1" | LC_ALL=C tr -d '\200-\277' | wc -c | tr -d '[:space:]'
}

trailers="$(trailer_notes "$RANGE" mobile/android/)"
# The shared cleaner leaves dotted bead ids such as (tc-ab12.3).
subjects="$(subject_notes "$RANGE" mobile/android/ '^(feat|fix)(\([^)]*\))?!?:' \
  | sed -E 's/[[:space:]]*\(tc-[a-z0-9.]+\)//g')"

out=""
while IFS= read -r note; do
  [ -z "$note" ] && continue
  candidate="${out:+$out
}- $note"
  # A line that does not fit is left out whole.
  if [ "$(char_count "$candidate")" -le "$LIMIT" ]; then
    out="$candidate"
  fi
done <<< "$(merge_notes "$trailers" "$subjects")"

printf '%s\n' "${out:-$STOCK}"
