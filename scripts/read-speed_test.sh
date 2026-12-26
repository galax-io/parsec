#!/usr/bin/env bash
#
# read-speed_test.sh — tests for read-speed.sh, and the check that the speed this repository
# shows is the one it measured.
#
# Hermetic: the script runs from a repository made here, beside a stub check-speed.sh that writes
# the runs a case asks for, and with a stub `sysctl` and `go` that name the machine.

# shellcheck disable=SC2016 # the patterns hold Markdown, with its backquotes
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

pass=0
fail=0
rc=0
out=""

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

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
repo="$tmp/repo"
stub="$tmp/stub"
page=docs/reference/reading-speed.md
mkdir -p "$repo/scripts" "$repo/docs/reference" "$stub"
cp "$here/read-speed.sh" "$repo/scripts/"

# The stub writes, for each side, the times of TIMES in milliseconds: the text log at
# 67.108864 MB and one million records, the binary one at the same size and four million.
cat >"$repo/scripts/check-speed.sh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$CALLS"
[ -z "${FAIL_MEASURE:-}" ] || { echo "check-speed: no" >&2; exit 2; }
codec=$2 out=$4
names="BenchmarkReader BenchmarkRunReader" records=1000000
[ "$codec" = text ] || { names="BenchmarkDecode BenchmarkDecodeToModel"; records=4000000; }
[ -z "${UNMEASURED:-}" ] || { echo "no" >"$out/base-failed.txt"; exit 0; }
for side in base head; do
  for name in $names; do
    for ms in $TIMES; do
      [[ $name != BenchmarkReader && $name != BenchmarkDecode ]] || ms=$((ms / 2))
      awk -v n="$name" -v ms="$ms" -v r="$records" 'BEGIN {
        printf "%s/synthetic-64MiB-12 \t 3\t %d ns/op\t %.2f MB/s\t %d items/op\t 9 allocs/op\n", n, ms * 1e6, 67108.864 / ms, r }'
    done
  done >"$out/$side.txt"
done
STUB
printf '#!/bin/sh\necho "Test CPU 1"\n' >"$stub/sysctl"
printf '#!/bin/sh\necho go1.99.0\n' >"$stub/go"
chmod +x "$repo/scripts/"*.sh "$stub/"*

cat >"$repo/README.md" <<'MD'
# lib

[![CI](ci.svg)](ci)
[![Read speed](old)](#how-fast-it-reads)

## How fast it reads

<!-- read-speed:begin -->
old
<!-- read-speed:end -->

After.
MD
cat >"$repo/$page" <<'MD'
# Reading speed

<!-- read-speed:begin -->
<!-- read-speed:end -->

Below.
MD
echo 'package lib' >"$repo/lib.go"
git init -q -b main "$repo"
git -C "$repo" config user.name test
git -C "$repo" config user.email test@example.com
git -C "$repo" add -A
git -C "$repo" commit -q -m one
git -C "$repo" tag v1.2.0
decoders="$(git -C "$repo" rev-parse --short=7 HEAD)"

# run <arguments...> — the script from the root of that repository.
run() {
  : >"$tmp/calls"
  cd "$repo" || exit 1
  out=$(PATH="$stub:$PATH" CALLS="$tmp/calls" TIMES="${TIMES:-200 201 202 203 204 230}" bash scripts/read-speed.sh "$@" 2>&1 </dev/null)
  rc=$?
  cd "$here" || exit 1
}
exits() { [ "$rc" -eq "$1" ]; }
says() { grep -qF -- "$1" <<<"$out"; }
readme_has() { grep -qF -- "$1" "$repo/README.md"; }
page_has() { grep -qF -- "$1" "$repo/$page"; }
unchanged() { [ -z "$(git -C "$repo" status --porcelain)" ]; }
restore() { git -C "$repo" checkout -q -- . && git -C "$repo" clean -qfd; }

echo "measure"
TIMES="200 200 200 200 200 200" run measure
check "it succeeds" exits 0
check "each codec is measured against itself" \
  test "$(cut -d' ' -f1-3 "$tmp/calls" | tr '\n' ' ')" = "measure text HEAD measure binary HEAD "
check "the text log has a badge: records, megabytes and the processor" \
  readme_has '[![Read speed, text log](https://img.shields.io/badge/text%20log-5.0M%20records%2Fs%20%C2%B7%20336%20MB%2Fs%20%C2%B7%20Test%20CPU%201-blue)](#how-fast-it-reads)'
check "the binary log has its own" \
  readme_has '[![Read speed, binary log](https://img.shields.io/badge/binary%20log-20.0M%20records%2Fs%20%C2%B7%20336%20MB%2Fs%20%C2%B7%20Test%20CPU%201-blue)](#how-fast-it-reads)'
check "the old badge is gone" test "$(grep -c 'Read speed' "$repo/README.md")" = 2
check "the text row: speed, records, size and time of ten million" readme_has '| Text | 336 | 5.0 M | 671 MB in 2.0 s |'
check "the binary row" readme_has '| Binary | 336 | 20.0 M | 168 MB in 0.5 s |'
check "the bytes of a record are explained" readme_has 'about 17 bytes in the binary log and 67 in the text one'
check "what stood in the section is replaced" test "$(grep -c '^old$' "$repo/README.md")" = 0
check "what stands after it is not touched" readme_has 'After.'
check "the README says what was measured, on what" readme_has 'v1.2.0, Test CPU 1'
check "the page has the reading into the model" page_has '| Text | canonical items | 336 | 5.0 M |'
check "and the wire records apart from it" page_has '| Text | wire records | 671 | 10.0 M |'
check "and the conditions" page_has '| parsec | v1.2.0, decoders as of `'"$decoders"'` |'
check "the Go version" page_has '| Go | go1.99.0 |'
check "the number of runs" page_has '| Runs | 12 of each benchmark, the median is shown |'
check "and what stands below the block" page_has 'Below.'
run check
check "check accepts what measure wrote" exits 0
restore

run measure
check "the median is shown, not the best run" readme_has '| Text | 331 |'
restore

TIMES="200 200 200 210 210 210" run measure
check "of an even number of runs it is the mean of the middle two" readme_has '| Text | 328 | 4.9 M |'
restore

TIMES="100 108 108 108 108 108" run measure
check "a median 8% above the fastest run is still quiet" exits 0
restore

echo "measure: refusals"
TIMES="100 109 109 109 109 109" run measure
check "9% above is not" exits 1
restore

TIMES="100 200 200 200 200 200" run measure
check "runs that spread are refused" exits 1
check "saying the machine was busy" says "the machine was busy"
check "and nothing is written" unchanged

FAIL_MEASURE=1 run measure
check "a measurement that failed exits 2" exits 2
check "and nothing is written after it" unchanged

UNMEASURED=1 run measure
check "a base that was not measured exits 2" exits 2
check "and nothing is written after that" unchanged

echo 'package lib' >"$repo/lib_test.go"
run measure
check "a Go file git does not know exits 2: it would be measured" exits 2
check "and says so" says "uncommitted"
git -C "$repo" add -A
git -C "$repo" commit -q -m "tests only"
run measure
check "a commit that leaves the decoders alone keeps the version and the commit" \
  page_has '| parsec | v1.2.0, decoders as of `'"$decoders"'` |'
restore
echo '// more' >>"$repo/lib_test.go"
run measure
check "an edited test file exits 2: the benchmarks are test files" exits 2
restore

echo '// more' >>"$repo/lib.go"
run measure
check "a decoder with uncommitted changes exits 2" exits 2
git -C "$repo" commit -q -am two
run measure
check "decoders changed after the last tag are not passed off as the tag" page_has '| parsec | v1.2.0 and the changes after it, decoders as of `'
restore

echo "check"
TIMES="200 200 200 200 200 200" run measure
git -C "$repo" add -A
git -C "$repo" commit -q -m measured
sed -i.bak 's/| Text | 336 |/| Text | 999 |/' "$repo/README.md" && rm "$repo/README.md.bak"
run check
check "a number changed by hand in the README fails" exits 1
check "and the file is named" says "README.md"
check "check changes nothing" readme_has '| Text | 999 |'
restore
sed -i.bak 's/log-20.0M/log-90.0M/' "$repo/README.md" && rm "$repo/README.md.bak"
run check
check "so does one in a badge" exits 1
restore
sed -i.bak '/Read speed, binary/d' "$repo/README.md" && rm "$repo/README.md.bak"
run check
check "so does a missing badge" exits 1
restore
sed -i.bak 's/go1.99.0/go2/' "$repo/$page" && rm "$repo/$page.bak"
run check
check "and one on the page" exits 1
check "which is named" says "$page"
run render
check "render writes them again from the measurement" unchanged
sed -i.bak '/Read speed/d' "$repo/README.md" && rm "$repo/README.md.bak"
run check
check "a README without either badge fails" exits 1
restore
sed -i.bak '/read-speed:end/d' "$repo/README.md" && rm "$repo/README.md.bak"
run render
check "a README without the end of the block is not rewritten" exits 2
check "so that the rest of it is not lost" readme_has 'After.'
restore
rm "$repo/scripts/read-speed.tsv"
run check
check "no measurement exits 2" exits 2
restore

echo "usage"
run
check "no command exits 2" exits 2
run weigh
check "an unknown command exits 2" exits 2
run --help
check "--help exits 0" exits 0

echo "this repository"
out=$(cd "$here/.." && bash scripts/read-speed.sh check 2>&1)
rc=$?
check "the speed in README.md and in docs/ is the one that was measured" exits 0

printf '\n%d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
