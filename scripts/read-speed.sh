#!/usr/bin/env bash
#
# read-speed.sh — measure how fast this library reads a log, and show it in README.md and docs/.
# Run `scripts/read-speed.sh --help` for full usage.

set -euo pipefail

# awk takes the decimal point from the locale: under a Russian one 455.2 reads as 455.
export LC_ALL=C

# How far the median may stand above the fastest run. A busy machine moves the median and not
# the fastest run; on a quiet one they are about 3% apart.
readonly SPREAD=8

readonly DATA=scripts/read-speed.tsv
readonly README=README.md
readonly PAGE=docs/reference/reading-speed.md

usage() {
  cat <<'USAGE'
read-speed.sh — the reading speed shown in README.md and docs/reference/reading-speed.md.

Usage:
  scripts/read-speed.sh measure   measure this checkout, about a minute; write the measurement to
                                  scripts/read-speed.tsv and show it
  scripts/read-speed.sh render    show the recorded measurement again, after an edit of this script
  scripts/read-speed.sh check     fail when README.md or docs/ shows anything but the measurement

Close what loads the machine before `measure`: it refuses runs that spread, and writes nothing.
Speeds measured on different machines cannot be compared.

Exit: 0 done | 1 the runs spread, or what is shown is not what was measured | 2 usage error, or
nothing could be measured.
USAGE
}

die() {
  echo "read-speed: $*" >&2
  exit 2
}

work=""
cleanup() { [ -z "$work" ] || rm -rf "$work"; }
trap cleanup EXIT

cpu() {
  sysctl -n machdep.cpu.brand_string 2>/dev/null ||
    sed -n 's/^model name[[:space:]]*: //p' /proc/cpuinfo 2>/dev/null | head -n 1
}

# The pathspecs of the code a measurement depends on.
decoders=('*.go' go.mod ':!*_test.go')

# version — the last tag, and whether the decoders changed after it.
version() {
  local tag
  tag="$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null)" || die "no version tag: fetch the tags first"
  if git diff --quiet "$tag" HEAD -- "${decoders[@]}"; then
    echo "$tag"
  else
    echo "$tag and the changes after it"
  fi
}

# medians <file...> — one line per benchmark: name, median ns/op, median MB/s, records per run,
# number of runs. Fails when a benchmark's median stands too far above its fastest run.
medians() {
  awk -v spread="$SPREAD" '
    function median(name, kind,    n, i, j, v, s) {
      n = runs[name]
      for (i = 1; i <= n; i++) {
        v = seen[name, kind, i]
        for (j = i - 1; j > 0 && s[j] > v; j--) s[j + 1] = s[j]
        s[j + 1] = v
      }
      fastest = s[1]
      return n % 2 ? s[(n + 1) / 2] : (s[n / 2] + s[n / 2 + 1]) / 2
    }
    /^Benchmark/ {
      name = $1
      sub(/\/.*/, "", name)
      if (!(name in runs)) order[++names] = name
      r = ++runs[name]
      for (i = 4; i <= NF; i++) {
        if ($i == "ns/op") seen[name, "time", r] = $(i - 1) + 0
        if ($i == "MB/s") seen[name, "speed", r] = $(i - 1) + 0
        if ($i == "items/op" || $i == "records/op") records[name] = $(i - 1) + 0
      }
    }
    END {
      for (k = 1; k <= names; k++) {
        name = order[k]
        speed = median(name, "speed")
        time = median(name, "time")
        if (time * 100 > fastest * (100 + spread)) {
          printf "read-speed: %s: the median run took %.0f%% longer than the fastest: the machine was busy\n", name, (time / fastest - 1) * 100 > "/dev/stderr"
          bad = 1
        }
        printf "%s\t%.0f\t%.2f\t%.0f\t%d\n", name, time, speed, records[name], runs[name]
      }
      exit bad
    }
  ' "$@"
}

measure() {
  local codec now commit processor
  [ -z "$(git status --porcelain -- '*.go' go.mod)" ] || die "Go files have uncommitted changes, and would be measured: commit them first"
  now="$(version)"
  commit="$(git log -1 --format=%H -- "${decoders[@]}")"
  processor="$(cpu)"
  [ -n "$processor" ] || die "cannot tell the processor"
  work="$(mktemp -d)"

  {
    printf 'version\t%s\n' "$now"
    printf 'commit\t%.7s\n' "$commit"
    printf 'date\t%s\n' "$(date +%Y-%m-%d)"
    printf 'cpu\t%s\n' "$processor"
    printf 'go\t%s\n' "$(go env GOVERSION)"
  } >"$work/data"
  for codec in text binary; do
    mkdir "$work/$codec"
    scripts/check-speed.sh measure "$codec" HEAD "$work/$codec" || die "$codec could not be measured"
    [ ! -e "$work/$codec/base-failed.txt" ] || die "$codec could not be measured: HEAD does not run the benchmarks"
    medians "$work/$codec/base.txt" "$work/$codec/head.txt" >>"$work/data" || exit 1
  done
  mv "$work/data" "$DATA"
  render
}

# blocks <what> — the badges, the README block or the page block, from the recorded measurement.
blocks() {
  awk -F'\t' -v what="$1" -v spread="$SPREAD" '
    function rate(name) { return records[name] / time[name] * 1000 }
    function bytes(name) { return speed[name] * time[name] / 1000 / records[name] }
    function log_row(log_name, name) {
      printf "| %s | %.0f | %.1f M | %.0f MB in %.1f s |\n", log_name, speed[name], rate(name), bytes(name) * 10, 10 / rate(name)
    }
    function page_row(log_name, kind, name) {
      printf "| %s | %s | %.0f | %.1f M |\n", log_name, kind, speed[name], rate(name)
    }
    function badge(log_name, name) {
      printf "[![Read speed, %s](https://img.shields.io/badge/%s-%s-blue)](#how-fast-it-reads)\n", log_name, escaped(log_name),
        escaped(sprintf("%.1fM records/s · %.0f MB/s · %s", rate(name), speed[name], fact["cpu"]))
    }
    function escaped(s) {
      gsub(/%/, "%25", s); gsub(/-/, "--", s); gsub(/_/, "__", s); gsub(/ /, "%20", s)
      gsub(/\//, "%2F", s); gsub(/\(/, "%28", s); gsub(/\)/, "%29", s); gsub(/·/, "%C2%B7", s)
      return s
    }
    NF == 2 { fact[$1] = $2 }
    NF == 5 { time[$1] = $2; speed[$1] = $3; records[$1] = $4; count = $5 }
    END {
      t = "BenchmarkRunReader"; b = "BenchmarkDecodeToModel"
      if (!(t in time) || !(b in time) || !("BenchmarkReader" in time) || !("BenchmarkDecode" in time)) exit 2
      if (what == "badge") {
        badge("text log", t)
        badge("binary log", b)
      } else if (what == "readme") {
        print "| Log | MB/s | Records/s | 10 million records |"
        print "|---|---:|---:|---:|"
        log_row("Text", t)
        log_row("Binary", b)
        printf "\nMB/s does not compare the two logs: a record takes about %.0f bytes in the binary log and %.0f in the text one.\n", bytes(b), bytes(t)
        printf "Compare the records.\n\nMeasured on %s, %s, one goroutine.\n", fact["version"], fact["cpu"]
      } else {
        print "| Log | What is read | MB/s | Records/s |"
        print "|---|---|---:|---:|"
        page_row("Text", "canonical items", t)
        page_row("Text", "wire records", "BenchmarkReader")
        page_row("Binary", "canonical items", b)
        page_row("Binary", "wire records", "BenchmarkDecode")
        print "\n| Condition | Value |"
        print "|---|---|"
        printf "| parsec | %s, decoders as of `%s` |\n", fact["version"], fact["commit"]
        printf "| Date | %s |\n| Processor | %s, one goroutine |\n| Go | %s |\n", fact["date"], fact["cpu"], fact["go"]
        printf "| Runs | %d of each benchmark, the median is shown |\n", count
      }
    }
  ' "$DATA"
}

# shown <file> — the file as the measurement has it, on stdout.
shown() {
  local file=$1 block=page
  [ "$file" != "$README" ] || block=readme
  blocks badge >"$work/badge"
  blocks "$block" >"$work/block"
  awk -v file="$file" -v readme="$README" -v badge="$work/badge" -v block="$work/block" '
    function put(path,    line) { while ((getline line < path) > 0) print line; close(path) }
    /^\[!\[Read speed/ { if (!badges++) put(badge); next }
    $0 == "<!-- read-speed:begin -->" { print; print ""; put(block); print ""; inside = 1; begins++; next }
    $0 == "<!-- read-speed:end -->" { inside = 0; ends++ }
    !inside
    END { if (begins != 1 || ends != 1 || inside || (file == readme && !badges)) exit 1 }
  ' "$file"
}

# prepare <file> — writes what the file must hold to $work/shown.
prepare() {
  [ -n "$work" ] || work="$(mktemp -d)"
  [ -s "$DATA" ] || die "no measurement in $DATA: run scripts/read-speed.sh measure"
  shown "$1" >"$work/shown"
}

render() {
  local file
  for file in "$README" "$PAGE"; do
    prepare "$file" || die "$file needs one read-speed block, from begin to end, and README.md a Read speed badge"
  done
  for file in "$README" "$PAGE"; do
    prepare "$file"
    cat "$work/shown" >"$file"
  done
}

verify() {
  local file wrong=0
  for file in "$README" "$PAGE"; do
    if ! prepare "$file" || ! diff -u "$file" "$work/shown"; then
      echo "read-speed: $file does not show the measurement in $DATA: run scripts/read-speed.sh render" >&2
      wrong=1
    fi
  done
  [ "$wrong" = 0 ] || exit 1
  echo "read-speed: README.md and docs/ show the measurement"
}

cd "$(dirname "${BASH_SOURCE[0]}")/.."
case "${1:-}" in
  measure) measure ;;
  render) render ;;
  check) verify ;;
  -h | --help) usage ;;
  *)
    usage >&2
    exit 2
    ;;
esac
