#!/usr/bin/env bash
#
# check-galaxio-cli_test.sh — tests for scripts/check-galaxio-cli.sh.
#
# Hermetic: every case builds a small library and a small consumer of it, which stand for parsec and galaxio-cli. The
# consumer requires a version that does not exist, so it builds with the library of the case or not at all. No network.

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-galaxio-cli.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

export GOTOOLCHAIN=local GOFLAGS='' GOWORK=off GOPROXY=off GOSUMDB=off

pass=0
fail=0
ok() {
  printf '  ✓ %s\n' "$1"
  pass=$((pass + 1))
}
bad() {
  printf '  ✗ %s\n     %s\n' "$1" "$2"
  fail=$((fail + 1))
}

lib="$tmp/parsec"
cli="$tmp/galaxio-cli"

# new_case — the library and its consumer as they are when nothing is broken.
new_case() {
  rm -rf "$lib" "$cli"
  mkdir -p "$lib/.github" "$lib/run" "$cli/report"
  echo main >"$lib/.github/galaxio-cli.ref"
  printf 'module github.com/galax-io/parsec\n\ngo 1.25\n' >"$lib/go.mod"
  printf 'package run\n\nfunc Find() int { return 1 }\n\nfunc Open() int { return 2 }\n' >"$lib/run/run.go"
  printf 'module example.com/cli\n\ngo 1.25\n\nrequire github.com/galax-io/parsec v0.0.1\n' >"$cli/go.mod"
  printf 'package report\n\nimport "github.com/galax-io/parsec/run"\n\nfunc Source() int { return run.Find() }\n' >"$cli/report/source.go"
  cat >"$cli/report/source_test.go" <<'GO'
package report

import (
	"testing"

	"github.com/galax-io/parsec/run"
)

func TestSource(t *testing.T) {
	if got := Source(); got != 1 {
		t.Fatalf("Source() = %d, want 1", got)
	}
	if got := run.Open(); got != 2 {
		t.Fatalf("Open() = %d, want 2", got)
	}
}
GO
}

# state — every file of both checkouts with its checksum.
state() { find "$lib" "$cli" -type f -exec cksum {} + | sort; }

run_check() {
  out="$(bash "$script" --root "$lib" "$@" 2>&1)"
  rc=$?
}

# expect <name> <code> <text of the output>
expect() {
  if [ "$rc" -eq "$2" ] && grep -qF -- "$3" <<<"$out"; then ok "$1"; else bad "$1" "rc=$rc, wanted $2 and '$3': $out"; fi
}

# replace_in <file> <old> <new>
replace_in() {
  local text
  text="$(<"$1")"
  printf '%s\n' "${text//"$2"/"$3"}" >"$1"
}

new_case
before="$(state)"
run_check test "$cli"
expect "nothing is broken: green" 0 "builds and passes its tests"
if [ "$before" = "$(state)" ]; then
  ok "both checkouts are left as they were"
else
  bad "both checkouts are left as they were" "$(find "$lib" "$cli" -type f)"
fi
out="$(cd "$tmp" && bash "$script" --root parsec test galaxio-cli 2>&1)"
rc=$?
expect "relative paths are taken" 0 "builds and passes its tests"

replace_in "$lib/run/run.go" Find Locate
run_check test "$cli"
expect "a function the code calls is renamed: the place is named" 1 "report/source.go:5"

new_case
replace_in "$lib/run/run.go" Open Reader
run_check test "$cli"
expect "a function only the tests call is renamed: the place is named" 1 "report/source_test.go:13"

new_case
replace_in "$lib/run/run.go" 'return 1' 'return 7'
run_check test "$cli"
expect "the behaviour changed: the test is named" 1 "TestSource"

new_case
replace_in "$cli/go.mod" 'require github.com/galax-io/parsec v0.0.1' ''
rm -r "$cli/report"
printf 'package cli\n' >"$cli/cli.go"
run_check test "$cli"
expect "a consumer that does not use the library is refused, for nothing was checked" 1 "does not require"

new_case
mkdir "$tmp/other"
cp -R "$lib/." "$tmp/other"
printf '\nreplace github.com/galax-io/parsec v0.0.1 => ../other\n' >>"$cli/go.mod"
replace_in "$lib/run/run.go" Find Locate
run_check test "$cli"
expect "a replacement the consumer has itself does not hide the break" 1 "report/source.go:5"

run_check test "$tmp/none"
expect "a directory that is not there is refused" 1 "no go.mod"
run_check test
expect "a missing directory argument is refused" 2 "Usage"
run_check other "$cli"
expect "an unknown command is refused" 2 "Usage"

# ref_is <name> <code> <output> <content of the file>
ref_is() {
  printf '%s' "$4" >"$lib/.github/galaxio-cli.ref"
  run_check ref
  expect "$1" "$2" "$3"
}
new_case
ref_is "the branch is printed" 0 "main" $'main\n'
ref_is "a branch with a slash is printed" 0 "feat/BCKLG-1-new.api" $'feat/BCKLG-1-new.api\n'
ref_is "an empty file is refused" 1 "one branch" ""
ref_is "two lines are refused" 1 "one branch" $'main\nother=1\n'
ref_is "a space is refused" 1 "one branch" $'main other\n'
ref_is "an option is refused" 1 "one branch" $'--upload-pack=x\n'
ref_is "a path upwards is refused" 1 "one branch" $'a/../b\n'
ref_is "a pull request of a fork is refused" 1 "one branch" $'refs/pull/1/head\n'
rm "$lib/.github/galaxio-cli.ref"
run_check ref
expect "a missing file is refused" 1 "galaxio-cli.ref"

printf '\ncheck-galaxio-cli_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
