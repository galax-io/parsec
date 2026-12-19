#!/usr/bin/env bash
#
# check-canary-compare.sh — the comparison gate of gatling-canary.yml, job compare.
#
# Usage: check-canary-compare.sh count <go-test-json>
#        check-canary-compare.sh plan <event> <runs-dir>
#
# count  prints on stdout the number of tests that passed in a `go test -json` log. A skipped test
#        is not a passed one, so a log with none exits 1: nothing was compared.
# plan   finds <runs-dir>/gatling-run-*, prints runs=<version>=<absolute dir>;… and
#        compare=run|skip (and partial=1 on a dispatch) for $GITHUB_OUTPUT. A dispatch that
#        downloaded a single run has nothing to compare it with: compare=skip, and the reason
#        goes to $GITHUB_STEP_SUMMARY (to stderr when there is none). No run at all exits 1.
# Exit codes: 0 decided, 1 nothing was compared or no run was found, 2 bad arguments.

set -euo pipefail

usage() {
  echo "usage: check-canary-compare.sh count <go-test-json> | plan <event> <runs-dir>" >&2
  exit 2
}

count() {
  local log=$1 passed
  [ -s "$log" ] || {
    echo "check-canary-compare: $log is missing or empty; no comparison test ran" >&2
    exit 1
  }
  passed=$(jq -r 'select(.Action == "pass" and .Test != null) | .Test' "$log" | wc -l | tr -d ' ')
  echo "$passed"
  if [ "$passed" -eq 0 ]; then
    echo "no comparison test ran" >&2
    exit 1
  fi
}

plan() {
  local event=$1 runs_dir dir v runs="" found=0 skip_line='сравнение пропущено: запрошена одна версия'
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
  if [ "$event" = "workflow_dispatch" ] && [ "$found" -eq 1 ]; then
    if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
      echo "$skip_line" >>"$GITHUB_STEP_SUMMARY"
    else
      echo "$skip_line" >&2
    fi
    echo "compare=skip"
  else
    echo "compare=run"
  fi
}

case "${1:-}" in
  count)
    [ "$#" -eq 2 ] || usage
    count "$2"
    ;;
  plan)
    [ "$#" -eq 3 ] || usage
    plan "$2" "$3"
    ;;
  *) usage ;;
esac
