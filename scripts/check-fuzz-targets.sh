#!/usr/bin/env bash
#
# check-fuzz-targets.sh — discover every Fuzz target in the module as a JSON matrix.
# Fails if `go test -list` fails for any package or if the matrix is empty.

set -euo pipefail

pairs=""
for pkg in $(go list ./...); do
  out="$(go test -list '^Fuzz' "$pkg")"
  targets="$(printf '%s\n' "$out" | grep '^Fuzz' || true)"
  for target in $targets; do
    pairs="${pairs}${pkg} ${target}\n"
  done
done

matrix="$(printf '%b' "$pairs" | jq -Rsc '
  split("\n") | map(select(length > 0) | split(" ") | {package: .[0], target: .[1]})')"
if [ "$(printf '%s' "$matrix" | jq 'length')" -eq 0 ]; then
  echo "no Fuzz target found in the module" >&2
  exit 1
fi

printf '%s\n' "$matrix"
