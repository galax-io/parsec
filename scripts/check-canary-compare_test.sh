#!/usr/bin/env bash
#
# check-canary-compare_test.sh — tests for scripts/check-canary-compare.sh.
#
# Hermetic: `count` reads fixture `go test -json` logs and `plan` reads fixture
# gatling-run-<version> directories and a fixture $GITHUB_STEP_SUMMARY. No Gatling, no network.

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-canary-compare.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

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

# ---- count --------------------------------------------------------------------
test_pass='{"Action":"pass","Package":"p","Test":"TestCanaryCrossVersion","Elapsed":0.1}'
pkg_pass='{"Action":"pass","Package":"p","Elapsed":0.2}'
test_skip='{"Action":"skip","Package":"p","Test":"TestCanaryCrossVersion","Elapsed":0}'

# counts <name> <log lines> <want rc> [want stdout line] — runs `count` on a log made of the lines.
counts() {
  local name=$1 lines=$2 want_rc=$3 want_out=${4:-}
  local log="$tmp/log.json"
  printf '%s' "$lines" >"$log"
  out="$(bash "$script" count "$log" 2>/dev/null)"
  rc=$?
  if [ "$want_rc" = zero ]; then
    [ "$rc" -eq 0 ] || {
      bad "$name" "rc=$rc out=$out, wanted 0"
      return
    }
  else
    [ "$rc" -ne 0 ] || {
      bad "$name" "rc=0 out=$out, wanted non-zero"
      return
    }
  fi
  if [ -n "$want_out" ] && ! printf '%s\n' "$out" | grep -qxF -- "$want_out"; then
    bad "$name" "out=$out, wanted a line '$want_out'"
    return
  fi
  ok "$name"
}

counts "U31: one passed test exits 0 and prints 1" "$test_pass"$'\n' zero "1"
counts "U32: several passed tests and package-level passes count the tests only" \
  "$test_pass"$'\n'"$test_pass"$'\n'"$test_pass"$'\n'"$pkg_pass"$'\n'"$pkg_pass"$'\n' zero "3"
counts "U33: a log whose only passes are package-level exits non-zero" "$pkg_pass"$'\n' nonzero
counts "U34: a log whose tests were all skipped exits non-zero" "$test_skip"$'\n'"$pkg_pass"$'\n' nonzero
counts "U35: an empty log exits non-zero" "" nonzero

out="$(bash "$script" count "$tmp/no-such-log.json" 2>/dev/null)"
rc=$?
[ "$rc" -ne 0 ] && ok "U36: a log that does not exist exits non-zero" || bad "U36: a log that does not exist exits non-zero" "rc=$rc out=$out"

# ---- plan ---------------------------------------------------------------------
# runs_dir <name> <version...> — a runs directory holding one gatling-run-<v> per version.
runs_dir() {
  local d="$tmp/$1"
  shift
  mkdir -p "$d/runs"
  for v in "$@"; do mkdir -p "$d/runs/gatling-run-$v"; done
  echo "$d"
}
# plan <dir> <event> <versions> [summary file] — in <dir>, with a relative runs directory; stdout in out, stderr in err.
plan() {
  local d=$1 event=$2 versions=$3 summary=${4:-}
  if [ -n "$summary" ]; then
    out="$(cd "$d" && GITHUB_STEP_SUMMARY="$summary" bash "$script" plan "$event" runs "$versions" 2>"$tmp/err")"
  else
    out="$(cd "$d" && env -u GITHUB_STEP_SUMMARY bash "$script" plan "$event" runs "$versions" 2>"$tmp/err")"
  fi
  rc=$?
  err="$(cat "$tmp/err")"
}
has() { printf '%s\n' "$out" | grep -qxF -- "$1"; }
hasnt() { ! printf '%s\n' "$out" | grep -q -- "^$1"; }

one='["3.15.1"]'
two='["3.12.0", "3.15.1"]'
skip_line='comparison skipped: a single version was requested'

# flat_dir <name> — what download-artifact leaves for a single artifact: its files right in runs/, no
# gatling-run-<version> directory.
flat_dir() {
  local d="$tmp/$1"
  mkdir -p "$d/runs"
  : >"$d/runs/simulation.log"
  echo "$d"
}

d="$(flat_dir a6)"
summary="$tmp/a6.summary"
plan "$d" workflow_dispatch "$one" "$summary"
if [ "$rc" -eq 0 ] && has compare=skip && grep -qF -- "$skip_line" "$summary"; then
  ok "A6: a dispatch of one version prints compare=skip and appends the skip line to the step summary"
else
  bad "A6: a dispatch of one version prints compare=skip and appends the skip line to the step summary" "rc=$rc out=$out summary=$(cat "$summary" 2>/dev/null)"
fi

d="$(runs_dir u37 3.12.0 3.15.1)"
plan "$d" workflow_dispatch "$two" "$tmp/u37.summary"
if [ "$rc" -eq 0 ] && has compare=run && has partial=1; then
  ok "U37: a dispatch with two runs prints compare=run and partial=1"
else
  bad "U37: a dispatch with two runs prints compare=run and partial=1" "rc=$rc out=$out"
fi

d="$(runs_dir u38 3.15.1)"
plan "$d" schedule "" "$tmp/u38.summary"
if [ "$rc" -eq 0 ] && has compare=run && hasnt partial; then
  ok "U38: a schedule with one run prints compare=run and no partial"
else
  bad "U38: a schedule with one run prints compare=run and no partial" "rc=$rc out=$out"
fi

d="$tmp/u39"
mkdir -p "$d/runs"
plan "$d" workflow_dispatch "$two" "$tmp/u39.summary"
[ "$rc" -eq 1 ] && ok "U39: no gatling-run-* directory exits 1" || bad "U39: no gatling-run-* directory exits 1" "rc=$rc out=$out"
d="$tmp/u39b"
mkdir -p "$d/runs"
plan "$d" schedule "" "$tmp/u39b.summary"
[ "$rc" -eq 1 ] && ok "U39: no gatling-run-* directory exits 1 on a schedule too" || bad "U39: no gatling-run-* directory exits 1 on a schedule too" "rc=$rc out=$out"

d="$(runs_dir u40 3.12.0 3.15.1)"
plan "$d" schedule "" "$tmp/u40.summary"
want="runs=3.12.0=$d/runs/gatling-run-3.12.0;3.15.1=$d/runs/gatling-run-3.15.1"
if [ "$rc" -eq 0 ] && has "$want"; then
  ok "U40: runs= holds <version>=<absolute dir> joined by ';' though the runs directory is relative"
else
  bad "U40: runs= holds <version>=<absolute dir> joined by ';' though the runs directory is relative" "rc=$rc out=$out wanted $want"
fi

d="$(flat_dir u41)"
summary="$tmp/u41.summary"
printf '## Gatling canary — across versions\n' >"$summary"
plan "$d" workflow_dispatch "$one" "$summary"
if grep -qxF '## Gatling canary — across versions' "$summary" && grep -qF -- "$skip_line" "$summary"; then
  ok "U41: the skip line is appended and the earlier summary is kept"
else
  bad "U41: the skip line is appended and the earlier summary is kept" "summary=$(cat "$summary")"
fi

d="$(flat_dir u65)"
plan "$d" workflow_dispatch "$one"
if [ "$rc" -eq 0 ] && has compare=skip && printf '%s\n' "$err" | grep -qF -- "$skip_line"; then
  ok "U65: GITHUB_STEP_SUMMARY unset: compare=skip, exit 0, the skip line on stderr"
else
  bad "U65: GITHUB_STEP_SUMMARY unset: compare=skip, exit 0, the skip line on stderr" "rc=$rc out=$out err=$err"
fi

# U72: a dispatch whose versions are not a list is not a decision.
d="$(runs_dir u72 3.12.0 3.15.1)"
for versions in "" '"3.15.1"' '[]' 'not json'; do
  plan "$d" workflow_dispatch "$versions" "$tmp/u72.summary"
  if [ "$rc" -eq 1 ] && hasnt compare=; then
    ok "U72: a dispatch with versions '$versions' exits 1 and decides nothing"
  else
    bad "U72: a dispatch with versions '$versions' exits 1 and decides nothing" "rc=$rc out=$out"
  fi
done

# ---- count, told the event ----------------------------------------------------
# counts_on <name> <event> <log lines> <want rc> <summary says why: yes|no>
nothing_line='comparison skipped: no two of the requested versions can be compared'
counts_on() {
  local name=$1 event=$2 lines=$3 want_rc=$4 want_line=$5 said=no
  local log="$tmp/on.json" summary="$tmp/on.summary"
  printf '%s' "$lines" >"$log"
  printf 'earlier\n' >"$summary"
  out="$(GITHUB_STEP_SUMMARY="$summary" bash "$script" count "$log" "$event" 2>/dev/null)"
  rc=$?
  grep -qF -- "$nothing_line" "$summary" && said=yes
  if [ "$rc" -eq "$want_rc" ] && [ "$said" = "$want_line" ] && grep -qxF earlier "$summary"; then
    ok "$name"
  else
    bad "$name" "rc=$rc said=$said out=$out, wanted rc=$want_rc said=$want_line"
  fi
}
test_fail='{"Action":"fail","Package":"p","Test":"TestCanaryCrossVersion","Elapsed":0}'
counts_on "U67: a dispatch whose comparisons were all skipped exits 0 and the summary says why" workflow_dispatch "$test_skip"$'\n'"$pkg_pass"$'\n' 0 yes
counts_on "U67: a dispatch with a passed comparison does not call it skipped" workflow_dispatch "$test_pass"$'\n'"$test_skip"$'\n' 0 no
counts_on "U68: a dispatch with an empty log exits 1" workflow_dispatch "" 1 no
counts_on "U68: a dispatch whose log names no test exits 1" workflow_dispatch "$pkg_pass"$'\n' 1 no
counts_on "U68: a dispatch with a failed comparison and no passed one exits 1" workflow_dispatch "$test_skip"$'\n'"$test_fail"$'\n' 1 no
counts_on "U69: a schedule whose comparisons were all skipped exits 1" schedule "$test_skip"$'\n' 1 no
counts_on "U69: a pull request whose comparisons were all skipped exits 1" pull_request "$test_skip"$'\n' 1 no

# ---- U42: usage ---------------------------------------------------------------
for args in "bogus" "" "count" "plan" "plan schedule" "plan schedule runs" "count a b c"; do
  # shellcheck disable=SC2086 # the arguments are the words of the case
  out="$(bash "$script" $args 2>&1)"
  rc=$?
  [ "$rc" -eq 2 ] && ok "U42: '$args' exits 2" || bad "U42: '$args' exits 2" "rc=$rc: $out"
done

printf '\ncheck-canary-compare_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
