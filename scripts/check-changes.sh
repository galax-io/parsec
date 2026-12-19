#!/usr/bin/env bash
#
# check-changes.sh — does a change set touch code? (ci.yml, job changes, step filter)
#
# Usage: git diff --no-renames --name-only | check-changes.sh
#
# Reads the changed paths on stdin, one per line (blank lines are dropped), and prints
# code=true or code=false for $GITHUB_OUTPUT.
#
#   1. A path of GUARDED is code, whatever else changed: a guarded file lives where
#      documentation lives but a gate reads it.
#   2. Otherwise a change set whose every path is prose or spec material (*.md, docs/,
#      specs/, .specify/) is not code.
#   3. Anything else is code, and so is a change set with no path at all: the gates run,
#      nothing is declared checked.
#
# GUARDED is matched exactly, not as a prefix.
# Exit codes: 0 decided, 2 bad arguments.

set -euo pipefail

GUARDED=(
  specs/003-canonical-model/contracts/nfr.yaml
)

if [ "$#" -gt 0 ]; then
  echo "check-changes: unknown argument: $1" >&2
  exit 2
fi

paths=()
while IFS= read -r path; do
  [ -n "$path" ] && paths+=("$path")
done

if [ "${#paths[@]}" -eq 0 ]; then
  echo "check-changes: no changed path was given; the gates run" >&2
  echo "code=true"
  exit 0
fi

for path in "${paths[@]}"; do
  for guarded in "${GUARDED[@]}"; do
    if [ "$path" = "$guarded" ]; then
      echo "code=true"
      exit 0
    fi
  done
done

# Matched here and not through `printf | grep -q`: grep leaves at its first match, printf dies of the
# closed pipe, and under pipefail a long change set with code in it would read as documentation.
for path in "${paths[@]}"; do
  case "$path" in
    *.md | docs/* | specs/* | .specify/*) ;;
    *)
      echo "code=true"
      exit 0
      ;;
  esac
done

echo "documentation only; the code gates have nothing to verify" >&2
echo "code=false"
