#!/usr/bin/env bash
#
# check-fuzz-targets_test.sh — tests for scripts/check-fuzz-targets.sh.
#
# Hermetic: every case is a tiny module in a temporary directory, listed by the real go. No network.

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-fuzz-targets.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

export GOTOOLCHAIN=local GOFLAGS='' GOWORK=off GOPROXY=off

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

new_mod() {
  local d="$tmp/$1"
  mkdir -p "$d"
  printf 'module example.com/m\n\ngo 1.25\n' >"$d/go.mod"
  echo "$d"
}
# fuzz_pkg <root> <dir> <target> — a package with one compiling Fuzz target.
fuzz_pkg() {
  mkdir -p "$1/$2"
  printf 'package %s\n' "$(basename "$2")" >"$1/$2/x.go"
  printf 'package %s\n\nimport "testing"\n\nfunc %s(f *testing.F) { f.Fuzz(func(t *testing.T, b []byte) {}) }\n' \
    "$(basename "$2")" "$3" >"$1/$2/x_fuzz_test.go"
}
plain_pkg() {
  mkdir -p "$1/$2"
  printf 'package %s\n' "$(basename "$2")" >"$1/$2/x.go"
}
# broken_fuzz_pkg <root> <dir> — a package whose *_fuzz_test.go does not compile.
broken_fuzz_pkg() {
  plain_pkg "$1" "$2"
  printf 'package %s\n\nfunc FuzzBroken(f *testing.F) {\n' "$(basename "$2")" >"$1/$2/x_fuzz_test.go"
}

run() { # <root> — status in rc, stdout in out, stderr in err
  local errf="$tmp/err"
  out="$(bash "$script" --root "$1" 2>"$errf")"
  rc=$?
  err="$(cat "$errf")"
}

# ---- U16: two packages with targets -------------------------------------------
d="$(new_mod u16)"
fuzz_pkg "$d" a FuzzA
fuzz_pkg "$d" b FuzzB
run "$d"
want='[{"package":"example.com/m/a","target":"FuzzA"},{"package":"example.com/m/b","target":"FuzzB"}]'
if [ "$rc" -eq 0 ] && [ "$out" = "$want" ]; then
  ok "U16: two packages with Fuzz targets give a compact JSON array of both pairs"
else
  bad "U16: two packages with Fuzz targets give a compact JSON array of both pairs" "rc=$rc out=$out"
fi

# ---- U17: a package without targets beside one with them ----------------------
d="$(new_mod u17)"
fuzz_pkg "$d" a FuzzA
plain_pkg "$d" b
run "$d"
want='[{"package":"example.com/m/a","target":"FuzzA"}]'
if [ "$rc" -eq 0 ] && [ "$out" = "$want" ]; then
  ok "U17: a package without Fuzz targets adds no pair and is not an error"
else
  bad "U17: a package without Fuzz targets adds no pair and is not an error" "rc=$rc out=$out"
fi

# ---- A3: a compiling Fuzz package beside one that does not compile ------------
d="$(new_mod a3)"
fuzz_pkg "$d" a FuzzA
broken_fuzz_pkg "$d" b
run "$d"
if [ "$rc" -ne 0 ]; then
  ok "A3: a package whose *_fuzz_test.go does not compile fails the listing"
else
  bad "A3: a package whose *_fuzz_test.go does not compile fails the listing" "rc=$rc out=$out"
fi

# ---- U18: the only Fuzz package does not compile ------------------------------
d="$(new_mod u18)"
broken_fuzz_pkg "$d" b
run "$d"
if [ "$rc" -ne 0 ] && printf '%s\n%s\n' "$out" "$err" | grep -q 'x_fuzz_test.go' &&
  ! printf '%s\n%s\n' "$out" "$err" | grep -qF 'no Fuzz target found'; then
  ok "U18: a module whose only Fuzz package does not compile fails with the compiler's error"
else
  bad "U18: a module whose only Fuzz package does not compile fails with the compiler's error" "rc=$rc out=$out err=$err"
fi

# ---- U19: no Fuzz target anywhere ---------------------------------------------
d="$(new_mod u19)"
plain_pkg "$d" a
run "$d"
if [ "$rc" -eq 1 ] && printf '%s\n%s\n' "$out" "$err" | grep -qF 'no Fuzz target found in the module'; then
  ok "U19: a module with no Fuzz target exits 1 with 'no Fuzz target found in the module'"
else
  bad "U19: a module with no Fuzz target exits 1 with 'no Fuzz target found in the module'" "rc=$rc out=$out err=$err"
fi

# ---- U20: a broken go.mod -----------------------------------------------------
d="$(new_mod u20)"
fuzz_pkg "$d" a FuzzA
printf 'this is not a go.mod\n' >"$d/go.mod"
run "$d"
if [ "$rc" -ne 0 ] && printf '%s\n' "$err" | grep -q 'go.mod'; then
  ok "U20: a broken go.mod exits non-zero with go list's stderr visible"
else
  bad "U20: a broken go.mod exits non-zero with go list's stderr visible" "rc=$rc out=$out err=$err"
fi

# ---- U21: an unknown argument -------------------------------------------------
d="$(new_mod u21)"
fuzz_pkg "$d" a FuzzA
out="$(cd "$d" && bash "$script" --bogus 2>&1)"
rc=$?
[ "$rc" -eq 2 ] && ok "U21: an unknown argument exits 2" || bad "U21: an unknown argument exits 2" "rc=$rc: $out"

printf '\ncheck-fuzz-targets_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
