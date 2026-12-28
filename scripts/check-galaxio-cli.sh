#!/usr/bin/env bash
#
# check-galaxio-cli.sh — galaxio-cli builds and passes its tests with the parsec of this checkout (verify.yml, job
# galaxio-cli).
#
# Usage: check-galaxio-cli.sh [--root <dir>] ref          print the branch of galaxio-cli to check with
#        check-galaxio-cli.sh [--root <dir>] test <dir>   check the galaxio-cli checked out in <dir>
#
# The branch is the one line of .github/galaxio-cli.ref: main, or the branch that already follows a deliberate breaking
# change. The checkout of galaxio-cli requires a released parsec; this one takes its place through a go.mod outside both
# trees, so neither changes. Building alone is not enough: some of parsec is called by the tests of galaxio-cli only.
# Exit codes: 0 passed, 1 did not pass or nothing could be checked, 2 bad arguments.

set -euo pipefail

module=github.com/galax-io/parsec

die() {
  echo "check-galaxio-cli: $1" >&2
  exit "${2:-1}"
}

usage() { die "Usage: check-galaxio-cli.sh [--root <dir>] ref | test <checkout of galaxio-cli>" 2; }

root="$(dirname "${BASH_SOURCE[0]}")/.."
if [ "${1:-}" = --root ]; then
  [ "$#" -ge 2 ] || usage
  root=$2
  shift 2
fi
root="$(cd "$root" && pwd -P)"

case "${1:-}:$#" in
  ref:1)
    file="$root/.github/galaxio-cli.ref"
    [ -f "$file" ] || die "there is no .github/galaxio-cli.ref"
    ref="$(<"$file")"
    if ! [[ "$ref" =~ ^[A-Za-z0-9][A-Za-z0-9._/-]*$ ]] || [[ "$ref" == *..* || "$ref" == refs/* ]]; then
      die ".github/galaxio-cli.ref must hold the name of one branch"
    fi
    echo "$ref"
    ;;
  test:2)
    [ -f "$2/go.mod" ] || die "no go.mod in $2"
    cd "$2"
    work="$(mktemp -d)"
    trap 'rm -rf "$work"' EXIT
    cp go.mod "$work/go.mod"
    if [ -f go.sum ]; then cp go.sum "$work/go.sum"; fi
    [ -n "$(go mod edit -json | jq -r --arg m "$module" '.Require[]? | select(.Path == $m) | .Version')" ] ||
      die "galaxio-cli does not require $module, so there is nothing to check"
    go mod edit -replace="$module=$root" "$work/go.mod"
    flags=(-mod=mod -modfile="$work/go.mod")
    go build "${flags[@]}" -o /dev/null ./...
    go test "${flags[@]}" -count=1 ./...
    echo "galaxio-cli builds and passes its tests with this parsec"
    ;;
  *) usage ;;
esac
