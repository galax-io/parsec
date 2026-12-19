#!/usr/bin/env bash
#
# check-tidy.sh — the `go mod tidy` hygiene gate of verify.yml, job quick.
#
# Usage: check-tidy.sh [--root <dir>]
#
# Judges the tree it is run in (or <dir>): runs `go mod tidy` and exits 0 only when the tree is
# the same afterwards. Any line of `git status --porcelain` fails it, an untracked go.sum
# included, which `git diff --exit-code` does not see.
# Exit codes: 0 clean, 1 not clean, tidy failed or not a git tree, 2 bad arguments.

set -euo pipefail

root=.
while [ "$#" -gt 0 ]; do
  case "$1" in
    --root)
      [ "$#" -ge 2 ] || {
        echo "check-tidy: --root needs a directory" >&2
        exit 2
      }
      root=$2
      shift 2
      ;;
    *)
      echo "check-tidy: unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

cd "$root"

git rev-parse --is-inside-work-tree >/dev/null 2>&1 || {
  echo "check-tidy: $root is not a git tree" >&2
  exit 1
}

go mod tidy || {
  echo "check-tidy: go mod tidy failed" >&2
  exit 1
}

status="$(git status --porcelain)"
if [ -n "$status" ]; then
  echo "check-tidy: go mod tidy changed the tree:" >&2
  printf '%s\n' "$status"
  exit 1
fi
