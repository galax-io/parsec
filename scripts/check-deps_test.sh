#!/usr/bin/env bash
#
# check-deps_test.sh — tests for scripts/check-deps.sh.
#
# Hermetic: every case is a tiny module in a temporary directory, listed by the real go. No
# network: GOPROXY=off, GOTOOLCHAIN=local, and the third-party module is a `replace` to a directory.

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-deps.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

export GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOFLAGS=-mod=mod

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

# new_mod <name> — an empty module root.
new_mod() {
  local d="$tmp/$1"
  mkdir -p "$d"
  printf 'module example.com/m\n\ngo 1.25\n' >"$d/go.mod"
  echo "$d"
}
# pkg <root> <dir> [file] [import] — one package of the standard library only (or importing <import>).
pkg() {
  local imp=${4:-fmt}
  mkdir -p "$1/$2"
  printf 'package %s\n\nimport _ "%s"\n' "$(basename "$2")" "$imp" >"$1/$2/${3:-x.go}"
}
# third_party <root> — a module example.com/thirdparty that go.mod replaces with a directory.
third_party() {
  local tp
  tp="$1/../tp-$(basename "$1")"
  mkdir -p "$tp"
  printf 'module example.com/thirdparty\n\ngo 1.25\n' >"$tp/go.mod"
  printf 'package thirdparty\n' >"$tp/t.go"
  printf '\nrequire example.com/thirdparty v0.0.0\nreplace example.com/thirdparty => %s\n' "$tp" >>"$1/go.mod"
}

# run <root> [args...] — status in rc, stdout and stderr together in out.
run() {
  local root=$1
  shift
  out="$(bash "$script" --root "$root" "$@" 2>&1)"
  rc=$?
}
expect_fail() { # <name> <text the output must hold>
  if [ "$rc" -ne 0 ] && printf '%s\n' "$out" | grep -qF -- "$2"; then
    ok "$1"
  else
    bad "$1" "rc=$rc, wanted non-zero and '$2': $out"
  fi
}

# ---- U6: standard library only ------------------------------------------------
d="$(new_mod u6)"
pkg "$d" model
pkg "$d" gatling
run "$d"
[ "$rc" -eq 0 ] && ok "U6: model/ and gatling/ that import the standard library only exit 0" ||
  bad "U6: model/ and gatling/ that import the standard library only exit 0" "rc=$rc: $out"

# ---- U7: a broken go.mod ------------------------------------------------------
d="$(new_mod u7)"
pkg "$d" model
pkg "$d" gatling
printf 'this is not a go.mod\n' >"$d/go.mod"
run "$d"
expect_fail "A2/U7: a broken go.mod exits non-zero and go list's own error is visible" "go.mod"

# ---- U8, U9: a missing directory ----------------------------------------------
d="$(new_mod u8)"
pkg "$d" gatling
run "$d"
expect_fail "A2/U8: a missing model/ exits non-zero and says model/ does not exist" "model/ does not exist"
d="$(new_mod u9)"
pkg "$d" model
run "$d"
expect_fail "A2/U9: a missing gatling/ exits non-zero and says gatling/ does not exist" "gatling/ does not exist"

# ---- U10: a third-party import in a non-test file -----------------------------
d="$(new_mod u10)"
third_party "$d"
pkg "$d" model x.go example.com/thirdparty
pkg "$d" gatling
run "$d"
expect_fail "U10: a third-party import under model/ exits non-zero and lists its ImportPath" "example.com/thirdparty"

# ---- U13: an import of a package of the main module ---------------------------
d="$(new_mod u13)"
pkg "$d" model
pkg "$d" gatling x.go example.com/m/model
run "$d"
[ "$rc" -eq 0 ] && ok "U13: an import of another package of the main module exits 0" ||
  bad "U13: an import of another package of the main module exits 0" "rc=$rc: $out"

# ---- U61, U62, U63: a directory that holds no package -------------------------
d="$(new_mod u61)"
mkdir -p "$d/model"
pkg "$d" gatling
run "$d"
expect_fail "A2/U61: model/ with no Go file exits non-zero and names ./model/..." "./model/..."
d="$(new_mod u62)"
pkg "$d" model
mkdir -p "$d/gatling"
run "$d"
expect_fail "A2/U62: gatling/ with no Go file exits non-zero and names ./gatling/..." "./gatling/..."
d="$(new_mod u63)"
pkg "$d" gatling
mkdir -p "$d/model"
printf '//go:build ignore\n\npackage model\n' >"$d/model/x.go"
run "$d"
expect_fail "A2/U63: model/ whose files are all excluded by a build tag exits non-zero and names ./model/..." "./model/..."

# ---- U64: the other side of U61–U63 -------------------------------------------
d="$(new_mod u64)"
pkg "$d" model
pkg "$d" gatling
run "$d"
[ "$rc" -eq 0 ] && ok "U64: one stdlib-only package each in model/ and gatling/ exit 0" ||
  bad "U64: one stdlib-only package each in model/ and gatling/ exit 0" "rc=$rc: $out"

# ---- A8, U11, U12: imports in test files --------------------------------------
d="$(new_mod a8)"
third_party "$d"
pkg "$d" model
printf 'package model\n\nimport _ "example.com/thirdparty"\n' >"$d/model/zz_repro_test.go"
pkg "$d" gatling
run "$d"
expect_fail "A8: a third-party import in model/zz_repro_test.go exits non-zero and prints example.com/thirdparty" "example.com/thirdparty"

d="$(new_mod u11)"
third_party "$d"
pkg "$d" model
pkg "$d" gatling
printf 'package gatling\n\nimport _ "example.com/thirdparty"\n' >"$d/gatling/zz_repro_test.go"
run "$d"
expect_fail "U11: the same import in a _test.go file under gatling/ exits non-zero and prints it" "example.com/thirdparty"

d="$(new_mod u12)"
pkg "$d" model
pkg "$d" gatling
printf 'package model_test\n\nimport "testing"\n\nfunc TestX(t *testing.T) {}\n' >"$d/model/x_test.go"
run "$d"
[ "$rc" -eq 0 ] && ok "U12: a stdlib-only module with an ordinary test exits 0 (the synthesized test packages are not third-party)" ||
  bad "U12: a stdlib-only module with an ordinary test exits 0" "rc=$rc: $out"

# ---- U14: the text of the script ----------------------------------------------
if ! grep -q 'had nothing to check' "$script" && ! grep -Eq 'go list.*2>/dev/null' "$script"; then
  ok "U14: no branch that ends 0 on 'had nothing to check', no 2>/dev/null on go list"
else
  bad "U14: no branch that ends 0 on 'had nothing to check', no 2>/dev/null on go list" "found in $script"
fi

# ---- U15: an unknown argument -------------------------------------------------
d="$(new_mod u15)"
pkg "$d" model
pkg "$d" gatling
out="$(cd "$d" && bash "$script" --bogus 2>&1)"
rc=$?
[ "$rc" -eq 2 ] && ok "U15: an unknown argument exits 2" || bad "U15: an unknown argument exits 2" "rc=$rc: $out"

printf '\ncheck-deps_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
