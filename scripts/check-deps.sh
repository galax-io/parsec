#!/usr/bin/env bash
#
# check-deps.sh — verify model/ and gatling/ depend on the Go standard library only,
# including dependencies imported from *_test.go files.

set -euo pipefail

for dir in model gatling; do
  if [ ! -d "$dir" ]; then
    echo "missing required directory: $dir/" >&2
    exit 1
  fi
done

for pkg in ./model/... ./gatling/...; do
  pkgs="$(go list "$pkg")"
  if [ -z "$pkgs" ]; then
    echo "go list returned no packages for $pkg" >&2
    exit 1
  fi

  deps="$(go list -deps -test -f '{{if not .Standard}}{{if .Module}}{{if not .Module.Main}}{{.ImportPath}}{{end}}{{end}}{{end}}' "$pkg")"
  if [ -n "$deps" ]; then
    echo "non-stdlib dependency found in $pkg:" >&2
    printf '%s\n' "$deps" >&2
    exit 1
  fi
done
