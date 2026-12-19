#!/usr/bin/env bash
#
# check-fuzz-targets.sh — every Fuzz target of the module, as the matrix of fuzz.yml.
#
# Usage: check-fuzz-targets.sh [--root <dir>]
#
# Prints a compact JSON array [{"package":"…","target":"Fuzz…"},…] on stdout. A failing
# `go list` or `go test -list` fails the script with its own message; the only thing not
# an error is a package that has no Fuzz target (grep finds nothing in its listing).
# Exit codes: 0 a non-empty matrix, 1 an error or no target, 2 bad arguments.

set -euo pipefail

root=.
while [ "$#" -gt 0 ]; do
  case "$1" in
    --root)
      [ "$#" -ge 2 ] || {
        echo "check-fuzz-targets: --root needs a directory" >&2
        exit 2
      }
      root=$2
      shift 2
      ;;
    *)
      echo "check-fuzz-targets: unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

cd "$root"

packages=$(go list ./...)

pairs=""
for pkg in $packages; do
  listing=$(go test -list '^Fuzz' "$pkg")
  for target in $(printf '%s\n' "$listing" | grep '^Fuzz' || [ "$?" -eq 1 ]); do
    pairs="$pairs$pkg $target\n"
  done
done

matrix=$(printf '%b' "$pairs" | jq -Rsc '
  split("\n") | map(select(length > 0) | split(" ") | {package: .[0], target: .[1]})')
if [ "$(printf '%s\n' "$matrix" | jq 'length')" -eq 0 ]; then
  echo "no Fuzz target found in the module" >&2
  exit 1
fi
printf '%s\n' "$matrix"
