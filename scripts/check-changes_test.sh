#!/usr/bin/env bash
#
# check-changes_test.sh — tests for scripts/check-changes.sh.
#
# Hermetic: the script reads paths on stdin and needs no git, so each case pipes a change set in.

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-changes.sh"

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

mirror=specs/003-canonical-model/contracts/nfr.yaml

# decides <name> <want> <paths...> — pipes the paths in, one per line, and wants stdout to be <want>.
decides() {
  local name=$1 want=$2
  shift 2
  out="$(printf '%s\n' "$@" | bash "$script" 2>/dev/null)"
  rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$want" ]; then ok "$name"; else bad "$name" "rc=$rc out=$out, wanted $want"; fi
}

decides "A4: only the guarded mirror nfr.yaml is code" code=true "$mirror"
decides "U22: the guarded mirror together with README.md is code (the guard comes before the documentation rule)" code=true "$mirror" README.md
decides "U23: only README.md is not code" code=false README.md
decides "U24: only a file under docs/ is not code" code=false docs/guide.txt
decides "U25: only a file of another spec is not code" code=false specs/001-ci-release-automation/spec.md
decides "U26: only a file under .specify/ is not code" code=false .specify/memory/constitution.txt
decides "U27: documentation together with a source file is code" code=true README.md gatling/x.go
decides "U28: nfr.yaml.bak alone is not code (the guarded path is matched exactly)" code=false "$mirror.bak"
decides "U29: a change set of one blank line is code, as ci.yml does today" code=true ""

# U70: a pipe that closes early must not turn code into documentation: the code path comes first, a long list after it.
many=()
for i in $(seq 1 5000); do many+=("docs/some/long/path/page-$i.md"); done
decides "U70: a code path before 5000 documentation paths is code" code=true a.go "${many[@]}"
decides "U70: 5000 documentation paths alone are not code" code=false "${many[@]}"

# U60: nothing on stdin at all.
out="$(bash "$script" </dev/null 2>"${TMPDIR:-/tmp}/check-changes-stderr.$$")"
rc=$?
err="$(cat "${TMPDIR:-/tmp}/check-changes-stderr.$$")"
rm -f "${TMPDIR:-/tmp}/check-changes-stderr.$$"
if [ "$rc" -eq 0 ] && [ "$out" = code=true ] && [ -n "$err" ]; then
  ok "U60: empty standard input is code=true with the reason on stderr"
else
  bad "U60: empty standard input is code=true with the reason on stderr" "rc=$rc out=$out err=$err"
fi

# U66: an unknown argument.
out="$(printf 'x.go\n' | bash "$script" --bogus 2>&1)"
rc=$?
[ "$rc" -eq 2 ] && ok "U66: an unknown argument exits 2" || bad "U66: an unknown argument exits 2" "rc=$rc: $out"

printf '\ncheck-changes_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
