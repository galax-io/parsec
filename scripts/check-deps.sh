#!/usr/bin/env bash
#
# check-deps.sh — model/ and gatling/ depend on the standard library only (verify.yml, job deps).
#
# Usage: check-deps.sh [--root <dir>]
#
# A dependency is third-party when it is neither the standard library nor a package of this
# module; a path pattern cannot tell those apart, and `go list -deps` prints the queried
# package itself. A missing directory, a pattern that names no package and a `go list` that
# fails are errors: none of them is a clean result.
# Exit codes: 0 clean, 1 a violation or an error, 2 bad arguments.

set -euo pipefail

root=.
while [ "$#" -gt 0 ]; do
  case "$1" in
    --root)
      [ "$#" -ge 2 ] || {
        echo "check-deps: --root needs a directory" >&2
        exit 2
      }
      root=$2
      shift 2
      ;;
    *)
      echo "check-deps: unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

cd "$root"

for dir in model gatling; do
  [ -d "$dir" ] || {
    echo "check-deps: $dir/ does not exist" >&2
    exit 1
  }
done

for pkg in ./model/... ./gatling/...; do
  listed=$(go list "$pkg")
  if [ -z "$listed" ]; then
    echo "check-deps: $pkg names no package" >&2
    exit 1
  fi
  deps=$(go list -deps -test -f '{{if not .Standard}}{{if not .Module.Main}}{{.ImportPath}}{{end}}{{end}}' "$pkg")
  if [ -n "$deps" ]; then
    echo "non-stdlib dependency found in $pkg:"
    echo "$deps"
    exit 1
  fi
done
