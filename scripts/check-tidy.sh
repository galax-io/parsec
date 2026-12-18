#!/usr/bin/env bash
#
# check-tidy.sh — verify `go mod tidy` leaves the working tree clean,
# including untracked files such as a newly generated go.sum.

set -euo pipefail

go mod tidy
status="$(git status --porcelain)"
if [ -n "$status" ]; then
  printf '%s\n' "$status"
  exit 1
fi
