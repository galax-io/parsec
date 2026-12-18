#!/usr/bin/env bash
#
# Hermetic tests for scripts/check-changes.sh.

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/check-changes.sh"
PASS=0
FAIL=0

ok() {
  PASS=$((PASS + 1))
  printf 'ok   - %s\n' "$1"
}

bad() {
  FAIL=$((FAIL + 1))
  printf 'FAIL - %s\n' "$1" >&2
}

expect_output() {
  local name="$1"
  local input="$2"
  local want="$3"
  local got
  got="$(printf '%s' "$input" | bash "$SCRIPT")"
  if [ "$got" = "$want" ]; then
    ok "$name"
  else
    bad "$name: got '$got', want '$want'"
  fi
}

expect_output \
  "guarded nfr.yaml mirror triggers code gates" \
  $'specs/003-canonical-model/contracts/nfr.yaml\n' \
  "code=true"

expect_output \
  "docs-only change skips code gates" \
  $'README.md\ndocs/guide.md\nspecs/001-ci-release-automation/spec.md\n.specify/memory/constitution.md\n' \
  "code=false"

expect_output \
  "empty input fails safe as code" \
  "" \
  "code=true"

expect_output \
  "mixed docs and code triggers code gates" \
  $'docs/guide.md\ngatling/binary/read.go\n' \
  "code=true"

printf 'check-changes_test: %d passed, %d failed\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
