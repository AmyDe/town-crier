# shellcheck shell=bash
# Shared by ios-release-notes.sh and android-release-notes.sh. Sourced, not run.
# BSD and GNU tools both run this: no GNU-only constructs (for example sed \U).

# release_range <previous-tag> <current-ref>: an empty previous tag means the
# whole history of the current ref.
release_range() {
  if [ -n "$1" ]; then
    printf '%s..%s\n' "$1" "$2"
  else
    printf '%s\n' "$2"
  fi
}

# trailer_notes <range> [path...]: the text of every `Release-Note:` trailer.
# With paths, only commits that touch them count.
# GitHub hard-wraps squash-commit bodies at ~72 chars, so a trailer authored as
# one line can arrive wrapped across several. Continuation lines are joined until
# a blank line, another `Key:` trailer or a markdown-ish line.
trailer_notes() {
  local range="$1"
  shift
  git log --format='%B' "$range" -- "$@" 2>/dev/null \
    | awk '
        function flush() { if (collecting) { print note; collecting = 0 } }
        {
          if (collecting) {
            if ($0 ~ /^[[:space:]]*$/ \
                || $0 ~ /^[[:alnum:]][[:alnum:]-]*:([[:space:]]|$)/ \
                || $0 ~ /^(---|\*|-[[:space:]]|#|<|`)/) {
              flush()
            } else {
              sub(/[[:space:]]+$/, "")
              note = note " " $0
              next
            }
          }
          if ($0 ~ /^[Rr]elease-[Nn]ote:[[:space:]]*/) {
            note = $0
            sub(/^[Rr]elease-[Nn]ote:[[:space:]]*/, "", note)
            sub(/[[:space:]]+$/, "", note)
            collecting = 1
          }
        }
        END { flush() }
      ' || true
}

# subject_notes <range> <path> [keep-regex]: cleaned subjects of the commits
# that touch the path and carry no trailer. A raw subject must match keep-regex.
# Skipping trailer-carrying commits stops a change from being listed twice
# without letting one source suppress the other.
subject_notes() {
  local range="$1" path="$2" keep="${3:-.}" h
  while IFS= read -r h; do
    [ -z "$h" ] && continue
    if git show -s --format='%B' "$h" 2>/dev/null | grep -qiE '^Release-Note:'; then
      continue
    fi
    git show -s --format='%s' "$h" 2>/dev/null
  done < <(git log --no-merges --format='%H' "$range" -- "$path" 2>/dev/null) \
    | grep -iE "$keep" \
    | grep -viE '^(chore|ci|docs|test|build|style|refactor|perf)(\([^)]*\))?!?:' \
    | sed -E 's/^(feat|fix)(\([^)]*\))?!?:[[:space:]]*//' \
    | sed -E 's/[[:space:]]*\(#[0-9]+\)//g; s/[[:space:]]*\(tc-[a-z0-9]+\)//g; s/[[:space:]]+$//' \
    | grep -viE 'bump.*version|marketing version|version bump' || true
}

# merge_notes <notes> <notes>: one list, without blanks or duplicates, with each
# first letter in capitals.
merge_notes() {
  # macOS awk aborts in a UTF-8 locale when substr splits a non-ASCII letter.
  printf '%s\n%s\n' "$1" "$2" \
    | LC_ALL=C awk 'NF && !seen[$0]++ {
        first = substr($0, 1, 1); second = substr($0, 2, 1)
        # Capitalise the lead char, but leave "iOS"/"macOS"-style words alone.
        if (first ~ /[a-z]/ && second !~ /[A-Z]/) $0 = toupper(first) substr($0, 2)
        print
      }'
}
