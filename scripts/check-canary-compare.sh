#!/usr/bin/env bash
#
# check-canary-compare.sh — the comparison gate of gatling-canary.yml, job compare.
#
# Usage: check-canary-compare.sh plan <event> <runs-dir> <versions>
#        check-canary-compare.sh count <go-test-json> [<event>]
#
# plan   finds <runs-dir>/gatling-run-*, prints runs=<version>=<absolute dir>;… and
#        compare=run|skip (and partial=1 on a dispatch) for $GITHUB_OUTPUT. No run at all exits 1.
#        A dispatch of one version has nothing to compare it with: compare=skip. That is read from
#        <versions>, the JSON list the dispatch asked for, and not from the directories: for a single
#        artifact download-artifact leaves the files right in <runs-dir>. Other events ignore <versions>.
# count  prints on stdout the number of tests that passed in a `go test -json` log. A skipped test
#        is not a passed one, so a log with none exits 1: nothing was compared. The one exception is
#        a dispatch whose comparisons were all skipped: whoever asked for the versions chose ones that
#        cannot be held to each other, such as one above the supported range.
#
# Both exceptions are written to $GITHUB_STEP_SUMMARY (to stderr when there is none), and each
# version is still held to its own report in the job run.
# Exit codes: 0 decided, 1 nothing was compared or no run was found, 2 bad arguments.

set -euo pipefail

usage() {
  echo "usage: check-canary-compare.sh plan <event> <runs-dir> <versions> | count <go-test-json> [<event>]" >&2
  exit 2
}

# say <line> — the reader of the run learns that nothing was compared.
say() {
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    echo "$1" >>"$GITHUB_STEP_SUMMARY"
  else
    echo "$1" >&2
  fi
}

plan() {
  local event=$1 versions=$3 runs_dir dir v requested runs="" found=0

  if [ "$event" = "workflow_dispatch" ]; then
    requested=$(jq -er 'if type == "array" and length > 0 then length else empty end' <<<"$versions") || {
      echo "check-canary-compare: the requested versions are not a JSON list: $versions" >&2
      exit 1
    }
    if [ "$requested" -eq 1 ]; then
      say "comparison skipped: a single version was requested"
      echo "compare=skip"
      return
    fi
  fi

  runs_dir=$(cd "$2" && pwd)
  for dir in "$runs_dir"/gatling-run-*; do
    [ -d "$dir" ] || continue
    found=$((found + 1))
    v=${dir#"$runs_dir"/gatling-run-}
    runs="${runs:+$runs;}$v=$dir"
  done
  if [ "$found" -eq 0 ]; then
    echo "check-canary-compare: no gatling-run-* directory in $2" >&2
    exit 1
  fi

  echo "runs=$runs"
  if [ "$event" = "workflow_dispatch" ]; then
    echo "partial=1"
  fi
  echo "compare=run"
}

# tests_that <action> <log> — how many tests of the log ended that way; packages are not tests.
tests_that() {
  jq -r --arg action "$1" 'select(.Action == $action and .Test != null) | .Test' "$2" | wc -l | tr -d ' '
}

count() {
  local log=$1 event=$2 passed skipped failed
  [ -s "$log" ] || {
    echo "check-canary-compare: $log is missing or empty; no comparison test ran" >&2
    exit 1
  }
  passed=$(tests_that pass "$log")
  echo "$passed"
  [ "$passed" -eq 0 ] || return 0

  skipped=$(tests_that skip "$log")
  failed=$(tests_that fail "$log")
  if [ "$event" = "workflow_dispatch" ] && [ "$skipped" -gt 0 ] && [ "$failed" -eq 0 ]; then
    say "comparison skipped: no two of the requested versions can be compared"
    return 0
  fi
  echo "no comparison test ran" >&2
  exit 1
}

case "${1:-}" in
  plan)
    [ "$#" -eq 4 ] || usage
    plan "$2" "$3" "$4"
    ;;
  count)
    [ "$#" -eq 2 ] || [ "$#" -eq 3 ] || usage
    count "$2" "${3:-}"
    ;;
  *) usage ;;
esac
