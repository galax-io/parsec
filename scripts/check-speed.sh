#!/usr/bin/env bash
#
# check-speed.sh — measure how fast this checkout parses a log against another commit, and
# decide whether the change may merge. Run `scripts/check-speed.sh --help` for full usage.

set -euo pipefail

# awk takes the decimal point from the locale: under a Russian one 455.2 reads as 455.
export LC_ALL=C

# What a slowdown is. Constants, not options: they are weakened only by a change a reviewer sees.
readonly LIMIT=15
readonly ROUNDS=6

readonly SIZE=synthetic-64MiB

usage() {
  cat <<'USAGE'
check-speed.sh — hold a change to the parse speed of its base.

Both versions are measured on one machine, in turns, by the same benchmarks: the ones of this
checkout. Six rounds each; the medians are compared.

  time and allocations grew by 15% or less      -> pass
  either grew by more than 15%                  -> fail, naming the benchmark
  these benchmarks do not build or run on the   -> fail: there is nothing to compare with
  base, and do on this checkout
  either of the two, with --allow-slower        -> pass, still naming it
  these benchmarks do not build or run on this  -> exit 2, with --allow-slower too
  checkout
  a measurement is missing or unreadable        -> exit 2, with --allow-slower too: the check
                                                   did not happen

Usage:
  scripts/check-speed.sh measure <codec> <base> <out-dir>
  scripts/check-speed.sh judge [--allow-slower] <codec> <out-dir>

  <codec>         text or binary
  <base>          the commit or branch to compare with
  <out-dir>       where measure writes the runs and judge reads them
  --allow-slower  the pull request carries the `slower` label: the slowdown is deliberate

To compare your branch with main:
  d="$(mktemp -d)"
  scripts/check-speed.sh measure text origin/main "$d" && scripts/check-speed.sh judge text "$d"

judge writes a table to $GITHUB_STEP_SUMMARY when that is set.

Exit: 0 may merge, or measured | 1 must not merge | 2 usage error, or the check did not happen.
USAGE
}

# die <reason> — the check did not happen.
die() {
  echo "check-speed: $*" >&2
  exit 2
}

misused() {
  echo "check-speed: $*" >&2
  usage >&2
  exit 2
}

# benchmarks_of <codec> — the names of the benchmarks that measure it.
benchmarks_of() {
  case "$1" in
    text) echo "BenchmarkReader BenchmarkRunReader" ;;
    binary) echo "BenchmarkDecode BenchmarkDecodeToModel" ;;
    *) misused "unknown codec $1" ;;
  esac
}

# files_of <codec> — the test files its benchmarks need. A benchmark binary is built from these
# alone, so that the rest of the package's tests, written for this checkout, need not build on
# the base.
files_of() {
  case "$1" in
    text) echo "bench_test.go synth_test.go" ;;
    binary) echo "bench_test.go synth_test.go build_test.go helpers_test.go" ;;
  esac
}

# work holds the tree of the base and both binaries while measure runs.
work=""
cleanup() {
  [ -n "$work" ] || return 0
  git worktree remove --force "$work/tree" >/dev/null 2>&1 || true
  rm -rf "$work"
}

# build <package directory> <binary> <file...> — from inside the package's own tree: from
# anywhere else, or through a workspace, go would take the decoder of another version.
build() {
  local package=$1 binary=$2
  shift 2
  (cd "$package" && GOWORK=off go test -c -tags=integration -o "$binary" "$@")
}

# measure <codec> <base> <out-dir> — the runs of both versions, or why the base has none. This
# checkout proves that its benchmarks run before the base is tried: what fails on both is not the
# base's fault, and the label must not let it through.
measure() {
  [ $# -eq 3 ] || misused "measure takes a codec, a base and a directory"
  local codec=$1 base=$2 out=$3 names files root package pattern round order side f
  names="$(benchmarks_of "$codec")"
  files="$(files_of "$codec")"
  root="$(git rev-parse --show-toplevel)"
  package="gatling/$codec"
  pattern="^(${names// /|})\$/^$SIZE\$"

  mkdir -p "$out"
  out="$(cd "$out" && pwd)"
  rm -f "$out/base.txt" "$out/head.txt" "$out/base-failed.txt"

  git rev-parse --verify --quiet "$base^{commit}" >/dev/null || die "no commit $base to compare with"
  trap cleanup EXIT
  work="$(mktemp -d)"

  # shellcheck disable=SC2086 # one argument per file
  build "$root/$package" "$work/head.test" $files >&2 || die "this checkout does not build with its benchmarks"
  if ! run_once head "$root" "$package" "$pattern" 1x >"$work/error.txt" 2>&1; then
    tail -n 20 "$work/error.txt" >&2
    die "the benchmark of this checkout failed"
  fi

  git -c core.hooksPath=/dev/null worktree add --quiet --detach "$work/tree" "$base" >&2 ||
    die "cannot check out $base"
  mkdir -p "$work/tree/$package"
  for f in $files; do
    cp "$root/$package/$f" "$work/tree/$package/$f"
  done
  # shellcheck disable=SC2086 # one argument per file
  if ! build "$work/tree/$package" "$work/base.test" $files >"$work/error.txt" 2>&1; then
    mv "$work/error.txt" "$out/base-failed.txt"
    echo "check-speed: $codec: the benchmarks of this checkout do not build on $base"
    return 0
  fi

  if ! run_once base "$root" "$package" "$pattern" 1x >"$work/error.txt" 2>&1; then
    mv "$work/error.txt" "$out/base-failed.txt"
    echo "check-speed: $codec: the benchmarks of this checkout do not run on $base"
    return 0
  fi

  for ((round = 1; round <= ROUNDS; round++)); do
    order="base head"
    [ $((round % 2)) -eq 1 ] || order="head base"
    for side in $order; do
      run_once "$side" "$root" "$package" "$pattern" 3x >>"$out/$side.txt" 2>&1 || {
        tail -n 20 "$out/$side.txt" >&2
        [ "$side" = head ] || die "the benchmark of the base failed"
        die "the benchmark of this checkout failed"
      }
    done
  done
  echo "check-speed: $codec: measured against $base, $ROUNDS rounds"
}

# run_once <side> <root> <package> <pattern> <benchtime> — one run of that side's binary, from
# inside its own package: the benchmarks look for the corpus by a relative path.
run_once() {
  local tree=$2
  [ "$1" = head ] || tree="$work/tree"
  (cd "$tree/$3" && "$work/$1.test" -test.run '^$' -test.bench "$4" -test.benchtime "$5")
}

# note — stdin to the job summary, when there is one.
note() {
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    cat >>"$GITHUB_STEP_SUMMARY"
  else
    cat >/dev/null
  fi
}

# advice <codec> — what the author of a slower change does next.
advice() {
  cat >&2 <<MSG
check-speed: to repeat the comparison on your machine:
  d="\$(mktemp -d)"
  scripts/check-speed.sh measure $1 origin/main "\$d" && scripts/check-speed.sh judge $1 "\$d"
If the slowdown is deliberate, say why in the description of the pull request, label it \`slower\`
and push a commit: a re-run of this job does not see a new label.
MSG
}

# compare <out-dir> <benchmark...> — one line per benchmark, its fields separated by "|": name,
# base and head speed, growth of time, base and head allocations, verdict. Fails, naming the
# reason, unless each file holds exactly $ROUNDS readable runs of each benchmark and no other.
# Growth is compared in whole numbers: in floating point 115 is more than 100 * 1.15.
compare() {
  local dir
  dir="$(cd "$1" && pwd)"
  shift
  awk -v want="$*" -v rounds="$ROUNDS" -v limit="$LIMIT" -v size="$SIZE" '
    function refuse(why) { print "check-speed: " why > "/dev/stderr"; refused = 1; exit 2 }
    function value(unit, least,    i) {
      for (i = 4; i <= NF; i++) if ($i == unit) break
      if (i > NF) refuse(side ".txt: a run of " name " has no " unit)
      if ($(i - 1) !~ /^-?[0-9]+(\.[0-9]+)?$/) refuse(side ".txt: a run of " name " has " $(i - 1) " for " unit)
      if ($(i - 1) + 0 < 0 || (least == "positive" && $(i - 1) + 0 == 0))
        refuse(side ".txt: a run of " name " has " $(i - 1) " for " unit)
      return $(i - 1) + 0
    }
    function median(side, name, unit,    n, i, j, v, s) {
      n = runs[side, name]
      for (i = 1; i <= n; i++) {
        v = seen[side, name, unit, i]
        for (j = i - 1; j > 0 && s[j] > v; j--) s[j + 1] = s[j]
        s[j + 1] = v
      }
      return n % 2 ? s[(n + 1) / 2] : (s[n / 2] + s[n / 2 + 1]) / 2
    }
    function count(v) { return v == int(v) ? sprintf("%d", v) : sprintf("%.1f", v) }
    BEGIN {
      n = split(want, names, " ")
      for (i = 1; i <= n; i++) { names[i] = names[i] "/" size; wanted[names[i]] = 1 }
    }
    FNR == 1 { side = FILENAME; sub(/.*\//, "", side); sub(/\.txt$/, "", side) }
    /^Benchmark/ {
      name = $1
      sub(/-[0-9]+$/, "", name)
      if (!(name in wanted)) refuse(side ".txt: " name " is not a benchmark of this codec")
      r = ++runs[side, name]
      seen[side, name, "time", r] = value("ns/op", "positive")
      seen[side, name, "speed", r] = value("MB/s", "positive")
      seen[side, name, "allocs", r] = value("allocs/op", "zero")
    }
    END {
      if (refused) exit 2
      split("base head", sides, " ")
      for (s = 1; s <= 2; s++) for (i = 1; i <= n; i++)
        if (runs[sides[s], names[i]] != rounds)
          refuse(sides[s] ".txt: " names[i] " ran " runs[sides[s], names[i]] + 0 " times, not " rounds)
      for (i = 1; i <= n; i++) {
        bt = median("base", names[i], "time"); ht = median("head", names[i], "time")
        ba = median("base", names[i], "allocs"); ha = median("head", names[i], "allocs")
        slower = ht * 100 > bt * (100 + limit)
        more = ha * 100 > ba * (100 + limit)
        verdict = "ok"
        if (slower || more)
          verdict = (slower ? "slower" : "") (slower && more ? " and " : "") (more ? "more allocations" : "") " than the " limit "% limit"
        printf "%s|%.1f|%.1f|%+.1f%%|%s|%s|%s\n", names[i], median("base", names[i], "speed"),
          median("head", names[i], "speed"), (ht / bt - 1) * 100, count(ba), count(ha), verdict
      }
    }
  ' "$dir/base.txt" "$dir/head.txt"
}

# judge_unmeasured <codec> <out-dir> <allow> — the answer when the base could not be measured.
judge_unmeasured() {
  local codec=$1 error="$2/base-failed.txt" allow=$3
  local why="the base cannot be measured: the benchmarks of this change do not build or run on it"

  [ -s "$error" ] || die "base-failed.txt is empty: it must hold the error"
  if [ -e "$2/base.txt" ] || [ -e "$2/head.txt" ]; then
    die "base-failed.txt stands next to measurements: the set is from two runs"
  fi

  echo "check-speed: $codec: $why:"
  sed 's/^/  /' "$error"
  {
    printf '**speed, %s:** %s.\n\n```text\n' "$codec" "$why"
    cat "$error"
    printf '```\n'
  } | note
  if [ "$allow" = 1 ]; then
    echo "check-speed: allowed: the pull request is labelled slower"
    return 0
  fi
  advice "$codec"
  return 1
}

judge() {
  local allow=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --allow-slower) allow=1 ;;
      -*) misused "unknown option $1" ;;
      *) break ;;
    esac
    shift
  done
  [ $# -eq 2 ] || misused "judge takes a codec and a directory"

  local codec=$1 dir=$2 names rows verdict f
  names="$(benchmarks_of "$codec")"

  if [ -e "$dir/base-failed.txt" ]; then
    judge_unmeasured "$codec" "$dir" "$allow"
    return
  fi

  for f in base head; do
    [ -s "$dir/$f.txt" ] || die "$dir/$f.txt is missing or empty"
  done
  # shellcheck disable=SC2086 # one argument per benchmark
  rows="$(compare "$dir" $names)" || exit 2

  awk -F'|' '{ printf "%s: %s -> %s MB/s, time %s, allocs %s -> %s: %s\n", $1, $2, $3, $4, $5, $6, $7 }' <<<"$rows"

  verdict="no benchmark is over the $LIMIT% limit"
  if grep -qv '|ok$' <<<"$rows"; then
    verdict="over the $LIMIT% limit"
    [ "$allow" = 0 ] || verdict="over the $LIMIT% limit, allowed: the pull request is labelled slower"
  fi
  {
    printf '**speed, %s:** %s.\n\n' "$codec" "$verdict"
    printf '| Benchmark | Base, MB/s | This change, MB/s | Time | Allocs, base | Allocs, this change | |\n'
    printf '|---|---|---|---|---|---|---|\n'
    sed 's/|/ | /g; s/^/| /; s/$/ |/' <<<"$rows"
  } | note

  echo "check-speed: $codec: $verdict"
  if grep -qv '|ok$' <<<"$rows" && [ "$allow" = 0 ]; then
    advice "$codec"
    return 1
  fi
}

case "${1:-}" in
  judge)
    shift
    judge "$@"
    ;;
  measure)
    shift
    measure "$@"
    ;;
  -h | --help) usage ;;
  "") misused "no command" ;;
  *) misused "unknown command $1" ;;
esac
