#!/usr/bin/env bash
#
# check-speed_test.sh — tests for check-speed.sh.
#
# Hermetic for `judge`: every case writes the measurements it is judged on, so nothing here
# depends on a clock. What is under test is the answer: 0 may merge, 1 must not, 2 the check
# did not happen. `measure` runs on a repository made here, with a stub `go`; its last cases let
# the real one build the benchmarks of this repository, and measure nothing.

# shellcheck disable=SC2016 # the patterns hold text as the script prints it, `slower` and $

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-speed.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

pass=0
fail=0

# check <description> <command...> — one assertion; the last run is printed when it fails.
check() {
  local description=$1
  shift
  if "$@"; then
    printf '  ✓ %s\n' "$description"
    pass=$((pass + 1))
  else
    printf '  ✗ %s\n     rc=%s out=%s\n' "$description" "$rc" "$out"
    fail=$((fail + 1))
  fi
}

rc=0
out=""
summary="$tmp/summary.md"

# run <arguments...> — the script, with its exit status in rc, its output in out and its
# job summary in $summary.
run() {
  : >"$summary"
  out=$(GITHUB_STEP_SUMMARY="$summary" bash "$script" "$@" 2>&1 </dev/null)
  rc=$?
}

exits() { [ "$rc" -eq "$1" ]; }
says() { grep -qF -- "$1" <<<"$out"; }
summary_says() { grep -qF -- "$1" "$summary"; }

# ---- the measurements ---------------------------------------------------------------

READER=BenchmarkReader/synthetic-64MiB
RUN_READER=BenchmarkRunReader/synthetic-64MiB
DECODE=BenchmarkDecode/synthetic-64MiB
TO_MODEL=BenchmarkDecodeToModel/synthetic-64MiB

six() { printf '%s %s %s %s %s %s' "$1" "$1" "$1" "$1" "$1" "$1"; }

# series <file> <name as printed> <times> <speeds> <allocations> — appends one line of
# benchmark output per time; the three lists have the same length.
series() {
  local file=$1 name=$2 i
  local -a times speeds allocs
  read -r -a times <<<"$3"
  read -r -a speeds <<<"$4"
  read -r -a allocs <<<"$5"
  for i in "${!times[@]}"; do
    printf '%s \t       3\t %s ns/op\t %s MB/s\t 900 records/op\t 2231 B/op\t %s allocs/op\n' \
      "$name" "${times[$i]}" "${speeds[$i]}" "${allocs[$i]}" >>"$file"
  done
}

# fresh — an empty directory for a set, in $dir.
sets=0
fresh() {
  sets=$((sets + 1))
  dir="$tmp/set$sets"
  mkdir "$dir"
  printf 'goos: linux\ngoarch: amd64\n' | tee "$dir/base.txt" >"$dir/head.txt"
}

# text_set <times> <speeds> <allocations> — a complete text set: RunReader the same on both
# sides, Reader 1000 ns/op, 100.0 MB/s and 100 allocs/op in the base and as given in the head.
text_set() {
  fresh
  local f
  for f in base head; do
    series "$dir/$f.txt" "$RUN_READER-4" "$(six 2000)" "$(six 50.0)" "$(six 40)"
  done
  series "$dir/base.txt" "$READER-4" "$(six 1000)" "$(six 100.0)" "$(six 100)"
  series "$dir/head.txt" "$READER-4" "$1" "$2" "$3"
}
same_text_set() { text_set "$(six 1000)" "$(six 100.0)" "$(six 100)"; }

# base_allocs <allocations> — replaces the base of Reader in the current set, allocations only.
base_allocs() {
  grep -vF "$READER" "$dir/base.txt" >"$dir/x"
  mv "$dir/x" "$dir/base.txt"
  series "$dir/base.txt" "$READER-4" "$(six 1000)" "$(six 100.0)" "$1"
}

# ---- judge: what passes and what does not ---------------------------------------------
echo "judge"

same_text_set
run judge text "$dir"
check "the same code passes, text" exits 0
check "and every benchmark is named ok" says "$READER: 100.0 -> 100.0 MB/s, time +0.0%, allocs 100 -> 100: ok"
check "both of them" says "$RUN_READER: 50.0 -> 50.0 MB/s, time +0.0%, allocs 40 -> 40: ok"
check "the summary has them too" summary_says "| $RUN_READER | 50.0 | 50.0 | +0.0% | 40 | 40 | ok |"

fresh
for f in base head; do
  series "$dir/$f.txt" "$DECODE" "$(six 1000)" "$(six 100.0)" "$(six 100)"
  series "$dir/$f.txt" "$TO_MODEL" "$(six 1000)" "$(six 100.0)" "$(six 100)"
done
run judge binary "$dir"
check "the same code passes, binary, with names that carry no processor count" exits 0
check "and both binary benchmarks are named" says "$TO_MODEL: 100.0 -> 100.0 MB/s"

text_set "$(six 500)" "$(six 200.0)" "$(six 50)"
run judge text "$dir"
check "a faster pull request passes" exits 0
check "and the gain is shown" says "$READER: 100.0 -> 200.0 MB/s, time -50.0%, allocs 100 -> 50: ok"

text_set "$(six 1150)" "$(six 87.0)" "$(six 100)"
run judge text "$dir"
check "time up by exactly 15% passes" exits 0

text_set "$(six 1151)" "$(six 86.9)" "$(six 100)"
run judge text "$dir"
check "time up by 15.1% fails" exits 1
check "and the line names the benchmark, the speeds, the percentage and the allocations" \
  says "$READER: 100.0 -> 86.9 MB/s, time +15.1%, allocs 100 -> 100: slower than the 15% limit"
check "the other benchmark is still ok" says "allocs 40 -> 40: ok"
check "the summary names the slower one" \
  summary_says "| $READER | 100.0 | 86.9 | +15.1% | 100 | 100 | slower than the 15% limit |"

text_set "$(six 1000)" "$(six 100.0)" "$(six 115)"
run judge text "$dir"
check "allocations up by exactly 15% pass" exits 0

text_set "$(six 1000)" "$(six 100.0)" "$(six 1151)"
base_allocs "$(six 1000)"
run judge text "$dir"
check "allocations up by 15.1% fail" exits 1
check "and are named" says "allocs 1000 -> 1151: more allocations than the 15% limit"

text_set "$(six 1000)" "$(six 100.0)" "$(six 33)"
base_allocs "$(six 32)"
run judge text "$dir"
check "one allocation more out of 32 passes" exits 0

text_set "$(six 1000)" "$(six 100.0)" "32 32 32 33 33 33"
base_allocs "$(six 32)"
run judge text "$dir"
check "a median between two counts is printed with its half" says "allocs 32 -> 32.5: ok"

text_set "$(six 1000)" "$(six 100.0)" "$(six 0)"
base_allocs "$(six 0)"
run judge text "$dir"
check "no allocations on either side passes" exits 0

text_set "$(six 1000)" "$(six 100.0)" "0 0 0 1 1 1"
base_allocs "$(six 0)"
run judge text "$dir"
check "any allocation over a base of none fails" exits 1
check "and is named" says "allocs 0 -> 0.5: more allocations than the 15% limit"

text_set "$(six 1200)" "$(six 83.3)" "$(six 130)"
run judge text "$dir"
check "time and allocations together fail" exits 1
check "and both are named" says "slower and more allocations than the 15% limit"

text_set "1000 1000 5000 1000 1000 1000" "100.0 100.0 20.0 100.0 100.0 100.0" "$(six 100)"
run judge text "$dir"
check "one slow run out of six changes nothing" exits 0
check "not even the printed speed" says "$READER: 100.0 -> 100.0 MB/s, time +0.0%"

text_set "1400 1000 1400 1000 1000 1400" "71.4 100.0 71.4 100.0 100.0 71.4" "$(six 100)"
run judge text "$dir"
check "three slow runs out of six move the mean of the middle two" exits 1
check "which is what is printed" says "$READER: 100.0 -> 85.7 MB/s, time +20.0%"

text_set "$(six 1150.9)" "$(six 86.9)" "$(six 100)"
mkdir "$tmp/bin"
cat >"$tmp/bin/awk" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\${LC_ALL:-unset}" >>"$tmp/locale.log"
exec $(command -v awk) "\$@"
STUB
chmod +x "$tmp/bin/awk"
PATH="$tmp/bin:$PATH" LC_ALL=ru_RU.UTF-8 run judge text "$dir"
check "awk reads the numbers in the C locale, whatever the contributor's is" \
  test "$(sort -u "$tmp/locale.log" 2>/dev/null)" = C
check "so the answer is the same" exits 1

# ---- judge: a deliberate slowdown -----------------------------------------------------
echo "judge --allow-slower"

run judge text "$dir"
check "without the label a slowdown fails" exits 1
check "and it says how to repeat the comparison" says "scripts/check-speed.sh measure text origin/main"
check "and how to let a deliberate one through" says 'label it `slower`'
check "and that a re-run does not see the label" says "push a commit"

run judge --allow-slower text "$dir"
check "with it the slowdown passes" exits 0
check "and is shown" says "time +15.1%, allocs 100 -> 100: slower than the 15% limit"
check "in the summary too" summary_says "+15.1% | 100 | 100 | slower than the 15% limit |"

text_set "$(six 1000)" "$(six 100.0)" "$(six 200)"
run judge --allow-slower text "$dir"
check "more allocations pass with it" exits 0
check "and are shown" says "more allocations than the 15% limit"

unbuildable_base() {
  fresh
  rm "$dir/base.txt" "$dir/head.txt"
  printf './bench_test.go:12:3: undefined: text.NewThing\n' >"$dir/base-failed.txt"
}
unbuildable_base
run judge text "$dir"
check "a base the pull request's benchmark does not build on fails without the label" exits 1
check "and the build error is shown" says "undefined: text.NewThing"
check "and what to do" says 'label it `slower`'
check "and the summary has the error" summary_says "undefined: text.NewThing"

run judge --allow-slower text "$dir"
check "and passes with it" exits 0
check "still showing the error" says "undefined: text.NewThing"

# ---- judge: a set that cannot be judged -------------------------------------------------
echo "judge: not a complete set"

# refused <description> <text of the reason> — the current set ends in 2, with the label too.
refused() {
  run judge text "$dir"
  check "$1: exits 2" exits 2
  check "$1: says why" says "$2"
  run judge --allow-slower text "$dir"
  check "$1: the label does not help" exits 2
}

# with_line <printf format> — a set whose head has five good lines of Reader and this one.
with_line() {
  text_set "1000 1000 1000 1000 1000" "100.0 100.0 100.0 100.0 100.0" "100 100 100 100 100"
  # shellcheck disable=SC2059
  printf "$1\n" "$READER-4" >>"$dir/head.txt"
}

same_text_set
rm "$dir/head.txt"
refused "no head.txt" "head.txt"

same_text_set
rm "$dir/base.txt"
refused "no base.txt" "base.txt"

same_text_set
: >"$dir/head.txt"
refused "an empty head.txt" "head.txt"

same_text_set
grep -vF "$RUN_READER" "$dir/head.txt" >"$dir/x"
mv "$dir/x" "$dir/head.txt"
refused "a benchmark missing from the head" "$RUN_READER"

same_text_set
series "$dir/base.txt" "BenchmarkFold/synthetic-64MiB-4" "$(six 1000)" "$(six 100.0)" "$(six 100)"
refused "a benchmark nobody asked for" "BenchmarkFold/synthetic-64MiB"

text_set "1000 1000 1000 1000 1000" "100.0 100.0 100.0 100.0 100.0" "100 100 100 100 100"
refused "five runs" "5"

same_text_set
series "$dir/head.txt" "$READER-4" 1000 100.0 100
refused "seven runs" "7"

with_line '%s 3 100.0 MB/s 100 allocs/op'
refused "a line without a time" "ns/op"
with_line '%s 3 1000 ns/op 100 allocs/op'
refused "a line without a speed" "MB/s"
with_line '%s 3 1000 ns/op 100.0 MB/s'
refused "a line without allocations" "allocs/op"
with_line '%s 3 0 ns/op 100.0 MB/s 100 allocs/op'
refused "a time of zero" "ns/op"
with_line '%s 3 -5 ns/op 100.0 MB/s 100 allocs/op'
refused "a negative time" "ns/op"
with_line '%s 3 1000 ns/op 0 MB/s 100 allocs/op'
refused "a speed of zero" "MB/s"
with_line '%s 3 1000 ns/op -1.5 MB/s 100 allocs/op'
refused "a negative speed" "MB/s"
with_line '%s 3 1000 ns/op 100.0 MB/s -1 allocs/op'
refused "negative allocations" "allocs/op"
with_line '%s 3 NaN ns/op 100.0 MB/s 100 allocs/op'
refused "a time that is not a number" "ns/op"

unbuildable_base
: >"$dir/base-failed.txt"
refused "an empty base-failed.txt" "base-failed.txt"

same_text_set
printf 'undefined: x\n' >"$dir/base-failed.txt"
refused "base-failed.txt next to measurements" "base-failed.txt"

# ---- measure: a stub go on a repository of two commits ----------------------------------
echo "measure"

# The stub builds a program that prints the runs of a benchmark. The build and every run go to
# journal.log with the version of the tree they belong to, their directory and arguments.
# FAIL_BUILD and FAIL_RUN name the version whose build or run fails.
stub="$tmp/stub"
journal="$tmp/journal.log"
mkdir "$stub"
cat >"$stub/program" <<'STUB'
#!/usr/bin/env bash
printf 'run %s %s %s\n' "$VERSION" "$(cat ../../version)|$(basename "$(pwd -P)")" "$*" >>"$JOURNAL"
[[ " ${FAIL_RUN:-} " != *" $VERSION "* ]] || { echo "panic: no corpus log found"; exit 1; }
echo "goos: linux"
for name in $NAMES; do
  printf '%s/synthetic-64MiB-4 \t 3\t 1000 ns/op\t 100.0 MB/s\t 100 allocs/op\n' "$name"
done
STUB
cat >"$stub/go" <<'STUB'
#!/usr/bin/env bash
version="$(cat ../../version)"
printf 'build %s %s %s\n' "$version" "$(basename "$(pwd -P)")" "$(cat bench_test.go)" >>"$JOURNAL"
printf 'workspace %s\n' "${GOWORK:-}" >>"$JOURNAL"
printf 'arguments %s\n' "$(sed 's/ -o [^ ]*//' <<<"$*")" >>"$JOURNAL"
[ "${FAIL_BUILD:-}" != "$version" ] || { echo "./bench_test.go:1:1: undefined: thing" >&2; exit 1; }
while [ "$1" != -o ]; do shift; done
{ printf '#!/usr/bin/env bash\nVERSION=%s\n' "$version"; tail -n +2 "$PROGRAM"; } >"$2"
chmod +x "$2"
STUB
# mktemp of macOS does not read TMPDIR, so the one here makes the directory where the test looks.
cat >"$stub/mktemp" <<STUB
#!/usr/bin/env bash
exec "$(command -v mktemp)" -d "$tmp/tmpdir/work.XXXXXX"
STUB
chmod +x "$stub/go" "$stub/mktemp"

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
repo="$tmp/repo"
git init -q -b main "$repo"
git -C "$repo" config user.name test
git -C "$repo" config user.email test@example.com
git -C "$repo" config core.hooksPath "$tmp/hooks"

# version_of_repo <version> — commits a tree of that version, its benchmark files included.
version_of_repo() {
  local codec f
  echo "$1" >"$repo/version"
  for codec in text binary; do
    mkdir -p "$repo/gatling/$codec"
    for f in bench synth build helpers; do
      echo "$1-$f" >"$repo/gatling/$codec/${f}_test.go"
    done
  done
  git -C "$repo" add -A
  git -C "$repo" commit -q -m "$1"
}
version_of_repo old
git -C "$repo" checkout -q -b change
version_of_repo new
git -C "$repo" worktree add -q "$tmp/main-is-open-here" main
mkdir "$tmp/hooks"
printf '#!/bin/sh\necho ran >>"%s"\n' "$tmp/hook.log" >"$tmp/hooks/post-checkout"
chmod +x "$tmp/hooks/post-checkout"
worktrees="$(git -C "$repo" worktree list)"

# measured <codec> <base> <out-dir> — `measure` from the root of the repository, journaled.
measured() {
  : >"$journal"
  mkdir -p "$tmp/tmpdir"
  names="BenchmarkReader BenchmarkRunReader"
  [ "$1" = text ] || names="BenchmarkDecode BenchmarkDecodeToModel"
  cd "$repo" || exit 1
  PATH="$stub:$PATH" PROGRAM="$stub/program" JOURNAL="$journal" NAMES="$names" run measure "$@"
  cd "$here" || exit 1
}

journaled() { grep -qxF -- "$1" "$journal"; }
nothing_left() {
  [ "$(git -C "$repo" worktree list)" = "$worktrees" ] && [ -z "$(git -C "$repo" status --porcelain)" ] &&
    [ -z "$(ls -A "$tmp/tmpdir")" ] && [ ! -e "$tmp/hook.log" ]
}
holds() { [ "$(cd "$1" 2>/dev/null && echo *)" = "$2" ]; }

GOWORK="$tmp/go.work" measured text main "$tmp/out/text"
check "it succeeds against a branch open elsewhere" exits 0
check "into a directory that was not there" holds "$tmp/out/text" "base.txt head.txt"
check "twelve runs, the order turned in every other round" \
  test "$(sed -n 's/^run \([a-z]*\) .* 3x$/\1/p' "$journal" | tr '\n' ' ')" = "old new new old old new new old old new new old "
check "after one trial run of each, this checkout first" \
  test "$(sed -n 's/^run \([a-z]*\) .* 1x$/\1/p' "$journal" | tr '\n' ' ')" = "new old "
check "the base is built in its own tree, with the benchmark of this checkout" journaled "build old text new-bench"
check "this checkout is built in its own" journaled "build new text new-bench"
check "outside any workspace, which would give the base the decoder of this checkout" \
  test "$(grep -cxF 'workspace off' "$journal")" = 2
check "from the files the benchmark needs" \
  test "$(grep -cxF 'arguments test -c -tags=integration bench_test.go synth_test.go' "$journal")" = 2
bench='-test.run ^$ -test.bench ^(BenchmarkReader|BenchmarkRunReader)$/^synthetic-64MiB$ -test.benchtime 3x'
check "the base runs in its own tree, only the benchmarks that are judged" journaled "run old old|text $bench"
check "and so does this checkout" journaled "run new new|text $bench"
check "nothing is left behind, and no hook ran" nothing_left
run judge text "$tmp/out/text"
check "judge reads what measure wrote" exits 0

measured binary main "$tmp/out/binary"
check "binary is measured too" exits 0
check "from its own files" \
  test "$(grep -cxF 'arguments test -c -tags=integration bench_test.go synth_test.go build_test.go helpers_test.go' "$journal")" = 2
bench='-test.run ^$ -test.bench ^(BenchmarkDecode|BenchmarkDecodeToModel)$/^synthetic-64MiB$ -test.benchtime 3x'
check "and its own benchmarks" journaled "run old old|binary $bench"
run judge binary "$tmp/out/binary"
check "judge reads it" exits 0

measured text main ../relative/out
check "a relative directory is taken from where the script was called" holds "$tmp/relative/out" "base.txt head.txt"

echo stale >"$tmp/out/text/base-failed.txt"
measured text main "$tmp/out/text"
check "an old set is replaced, not added to" holds "$tmp/out/text" "base.txt head.txt"
check "six runs in it" test "$(grep -c '^BenchmarkReader' "$tmp/out/text/base.txt")" = 6

FAIL_BUILD=old measured text main "$tmp/out/text"
check "a base that does not build is an answer, not a failure" exits 0
check "it is recorded, and the old runs are gone" holds "$tmp/out/text" "base-failed.txt"
check "with the build error" grep -qF 'undefined: thing' "$tmp/out/text/base-failed.txt"
check "nothing is left behind after it" nothing_left

FAIL_BUILD=new measured text main "$tmp/out/text"
check "a checkout that does not build exits 2" exits 2
check "and says which" says "this checkout does not build"
check "with the build error" says "undefined: thing"
check "nothing is left behind after it" nothing_left

FAIL_RUN=old measured text main "$tmp/out/text"
check "a base these benchmarks fail on is an answer too" exits 0
check "it is recorded, and the runs are gone" holds "$tmp/out/text" "base-failed.txt"
check "with the output of the run" grep -qF 'no corpus log found' "$tmp/out/text/base-failed.txt"
check "nothing is left behind after it" nothing_left
run judge text "$tmp/out/text"
check "it fails without the label" exits 1
run judge --allow-slower text "$tmp/out/text"
check "and passes with it" exits 0

FAIL_RUN="old new" measured text main "$tmp/out/text"
check "benchmarks that fail on both versions are this checkout's fault" exits 2
check "and it says so" says "the benchmark of this checkout failed"
check "with nothing recorded for judge to pass" test ! -e "$tmp/out/text/base-failed.txt"

FAIL_BUILD=old FAIL_RUN=new measured text main "$tmp/out/text"
check "a checkout whose benchmarks fail is refused even when the base does not build" exits 2
check "with nothing recorded for judge to pass then either" test ! -e "$tmp/out/text/base-failed.txt"

FAIL_RUN=new measured text main "$tmp/out/text"
check "a run of this checkout that fails exits 2" exits 2
check "and says which" says "the benchmark of this checkout failed"

measured text no-such-branch "$tmp/out/text"
check "an unknown base exits 2" exits 2
check "and is named" says "no commit no-such-branch"
check "nothing is left behind after it" nothing_left

measured json main "$tmp/out/json"
check "measure refuses an unknown codec" exits 2
check "naming it" says "unknown codec json"
measured text main
check "measure refuses a missing argument" exits 2

# ---- measure: the files of each benchmark build with the real go --------------------------
echo "measure: this repository"

# The stub lets the real go build and then puts the program that prints in place of the result.
real="$tmp/real"
mkdir "$real"
cat >"$real/go" <<STUB
#!/usr/bin/env bash
"$(command -v go)" "\$@" || exit
while [ "\$1" != -o ]; do shift; done
{ printf '#!/usr/bin/env bash\nVERSION=head\n'; tail -n +2 "\$PROGRAM" | grep -v '^printf .run'; } >"\$2"
STUB
chmod +x "$real/go"

for codec in text binary; do
  names="BenchmarkReader BenchmarkRunReader"
  [ "$codec" = text ] || names="BenchmarkDecode BenchmarkDecodeToModel"
  cd "$here/.." || exit 1
  PATH="$real:$PATH" PROGRAM="$stub/program" NAMES="$names" run measure "$codec" HEAD "$tmp/real-$codec"
  cd "$here" || exit 1
  check "the benchmark files of $codec build without the rest of the package's tests" exits 0
  check "in the base too" holds "$tmp/real-$codec" "base.txt head.txt"
done

# ---- a directory whose name awk could take for an assignment --------------------------------
same_text_set
mv "$dir" "$tmp/a=b"
cd "$tmp" || exit 1
run judge text a=b
cd "$here" || exit 1
check "a relative directory named a=b is read" exits 0
run judge text "$tmp/not-there"
check "a directory that is not there exits 2" exits 2

# ---- usage --------------------------------------------------------------------------------
echo "usage"
same_text_set
run judge json "$dir"
check "an unknown codec exits 2" exits 2
check "and is named" says "json"
run judge --force text "$dir"
check "an unknown option exits 2" exits 2
check "and is named" says "--force"
run judge text
check "a missing directory argument exits 2" exits 2
run judge text "$dir" extra
check "an argument too many exits 2" exits 2
run
check "no command exits 2" exits 2
run weigh text "$dir"
check "an unknown command exits 2" exits 2
run --help
check "--help exits 0" exits 0
check "and shows both commands" says "measure <codec> <base> <out-dir>"
check "it runs by its name, as the instructions call it" test -x "$script"

printf '\n%d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
