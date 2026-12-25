#!/usr/bin/env bash
# Generate the user-facing iOS release-notes changelog for TestFlight / App Store.
#
# Why this exists (tc-9sef): the GitHub release body is an *engineering*
# changelog — backend scopes, bead IDs, PR numbers, internal jargon — and must
# never be shown to App Store users verbatim. This script derives concise,
# user-centric notes deterministically, with no LLM or human in the loop, so it
# can run unattended in CD.
#
# Each user-facing change contributes one note; the two sources are MERGED, not
# ranked (an early "first tier wins" design let a single trailer suppress every
# sibling commit's note — that is how a multi-PR range silently dropped the
# onboarding-wizard launch, tc-0557). Per change, in commit order:
#   1. If the commit carries `Release-Note:` trailer(s), use them verbatim,
#      unless it changes mobile/android/ and nothing under mobile/ios/.
#      Authored, plain-English copy — the way to get polished notes:
#          Release-Note: Saved searches now refresh the moment an application changes.
#   2. Otherwise, if it is a user-facing mobile/ios/ commit, use its subject with
#      the conventional-commit `type(scope):` prefix, `(#NN)` PR refs and
#      `(tc-xxxx)` bead IDs stripped. Explicitly non-user-facing types
#      (chore/ci/docs/test/build/style/refactor/perf) and version-bump plumbing
#      are excluded. This also catches subjects that LOST their feat/fix prefix
#      during squash-merge (e.g. a plain "iOS onboarding wizard: ..." title).
#   3. If nothing qualifies, a stock catch-all line.
# A commit's own subject is never emitted alongside its trailer (no duplicates).
#
# Usage: ios-release-notes.sh <previous-tag> <current-ref>
#   <previous-tag> may be empty (first release / workflow_dispatch) — the range
#   then becomes the full history reachable from <current-ref>.
#
# Prints the changelog to stdout. Output is capped at 3900 chars (TestFlight's
# changelog limit is 4000). Runs on macOS CI, so it sticks to BSD-portable
# sed/awk/grep — no GNU-only constructs (e.g. sed \U).

set -euo pipefail

PREV="${1:-}"
CURRENT="${2:-HEAD}"

# shellcheck source=lib/release-notes.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib/release-notes.sh"

RANGE="$(release_range "$PREV" "$CURRENT")"

STOCK="Bug fixes and performance improvements."

# Trailers count from any commit but an Android-only one, subjects only from
# mobile/ios/ commits.
trailers="$(trailer_notes_skipping "$(android_only_commits "$RANGE")" "$RANGE")"
subjects="$(subject_notes "$RANGE" mobile/ios/)"
notes="$(merge_notes "$trailers" "$subjects")"

# --- Stock catch-all ---------------------------------------------------------
if [ -z "$notes" ]; then
  printf '%s\n' "$STOCK"
  exit 0
fi

# Bulletise and cap at TestFlight's limit.
printf '%s\n' "$notes" | sed -E 's/^/- /' | head -c 3900
