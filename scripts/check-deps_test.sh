#!/usr/bin/env bash
#
# Hermetic tests for scripts/check-deps.sh (no network).

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/check-deps.sh"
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

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Case 1: missing model/ fails and names model/.
repo_missing="$tmp/missing"
mkdir -p "$repo_missing/gatling"
if (cd "$repo_missing" && bash "$SCRIPT") >"$tmp/out" 2>&1; then
  bad "missing model/ should fail"
elif grep -q 'model/' "$tmp/out"; then
  ok "missing model/ fails and names model/"
else
  bad "missing model/ failed with unexpected message: $(cat "$tmp/out")"
fi

# Case 2: broken go.mod fails without silencing stderr.
repo_broken="$tmp/broken"
mkdir -p "$repo_broken/model" "$repo_broken/gatling"
printf 'module broken syntax !!!\n' >"$repo_broken/go.mod"
printf 'package model\n' >"$repo_broken/model/model.go"
printf 'package gatling\n' >"$repo_broken/gatling/gatling.go"

if (cd "$repo_broken" && bash "$SCRIPT") >"$tmp/out" 2>&1; then
  bad "broken go.mod should fail"
elif [ -s "$tmp/out" ]; then
  ok "broken go.mod fails with stderr output"
else
  bad "broken go.mod failed silently"
fi

# Case 3: *_test.go under model/ importing a third-party module (via local replace) fails.
third="$tmp/thirdparty"
mkdir -p "$third"
printf 'module example.com/thirdparty\n\ngo 1.25\n' >"$third/go.mod"
printf 'package thirdparty\n\nfunc Answer() int { return 42 }\n' >"$third/thirdparty.go"

repo_testdep="$tmp/testdep"
mkdir -p "$repo_testdep/model" "$repo_testdep/gatling"
cat >"$repo_testdep/go.mod" <<EOF
module example.com/app

go 1.25

require example.com/thirdparty v0.0.0

replace example.com/thirdparty => $third
EOF
printf 'package model\n' >"$repo_testdep/model/model.go"
cat >"$repo_testdep/model/zz_repro_test.go" <<'EOF'
package model_test

import (
	"testing"

	"example.com/thirdparty"
)

func TestUsesThirdParty(t *testing.T) {
	if thirdparty.Answer() != 42 {
		t.Fatal("unexpected answer")
	}
}
EOF
printf 'package gatling\n' >"$repo_testdep/gatling/gatling.go"

if (cd "$repo_testdep" && bash "$SCRIPT") >"$tmp/out" 2>&1; then
  bad "third-party import in model/*_test.go should fail"
elif grep -q 'example.com/thirdparty' "$tmp/out"; then
  ok "third-party import in model/*_test.go fails and names the import"
else
  bad "third-party import in model/*_test.go failed without naming import: $(cat "$tmp/out")"
fi

# Case 4: clean stdlib-only module passes (including *_test.go using stdlib).
repo_clean="$tmp/clean"
mkdir -p "$repo_clean/model" "$repo_clean/gatling"
printf 'module example.com/clean\n\ngo 1.25\n' >"$repo_clean/go.mod"
printf 'package model\n' >"$repo_clean/model/model.go"
cat >"$repo_clean/model/model_test.go" <<'EOF'
package model_test

import "testing"

func TestClean(t *testing.T) {}
EOF
printf 'package gatling\n' >"$repo_clean/gatling/gatling.go"

if (cd "$repo_clean" && bash "$SCRIPT") >"$tmp/out" 2>&1; then
  ok "clean stdlib-only module passes"
else
  bad "clean stdlib-only module failed: $(cat "$tmp/out")"
fi

printf 'check-deps_test: %d passed, %d failed\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
