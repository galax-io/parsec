#!/usr/bin/env bash
# gate_workflows_test.sh — what the gate workflows promise: each gate that decides a result is a script of
# scripts/ with a suite of its own, and the workflow calls it. Reads the workflows as text.
# shellcheck disable=SC2016 # the patterns hold the text of a workflow, `${{ }}` and `$VAR` as written there
set -uo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
WF="$ROOT/.github/workflows"
VERIFY="$WF/verify.yml"
FUZZ="$WF/fuzz.yml"
CANARY="$WF/gatling-canary.yml"
CI="$WF/ci.yml"

pass=0
fail=0
check() {
  local description=$1
  shift
  if "$@"; then
    printf '  PASS %s\n' "$description"
    pass=$((pass + 1))
  else
    printf '  FAIL %s\n' "$description" >&2
    fail=$((fail + 1))
  fi
}
contains() { [ -f "$1" ] && grep -Eq -- "$2" "$1"; }
# The text goes in as a here-string: grep -q leaves at the first match, and a printf still writing
# into a pipe would then fail the pipeline.
contains_text() { grep -Eq -- "$2" <<<"$1"; }
lacks_text() { ! grep -Eq -- "$2" <<<"$1"; }
count_after_go_test() { # <step text>
  local g c
  g=$(printf '%s\n' "$1" | grep -n 'go test -tags=canary' | head -n 1 | cut -d: -f1)
  c=$(printf '%s\n' "$1" | grep -n 'check-canary-compare\.sh count' | head -n 1 | cut -d: -f1)
  [ -n "$g" ] && [ -n "$c" ] && [ "$c" -gt "$g" ]
}
lacks() { [ -f "$1" ] && ! grep -Eq -- "$2" "$1"; }

# job_of <file> <job> — the text of one job: from its key to the next job.
job_of() { awk -v j="  $2:" '$0 == j { on = 1; next } on && /^  [A-Za-z_-]+:/ { exit } on' "$1"; }
# step_of <file> <job> <needle> — the text of the step of that job which holds the needle.
step_of() {
  job_of "$1" "$2" | awk -v n="$3" '
    /^      - / { if (hit) print buf; buf = ""; hit = 0 }
    { buf = buf $0 "\n"; if (index($0, n)) hit = 1 }
    END { if (hit) printf "%s", buf }' | head -n 200
}

check 'U43: verify.yml quick calls check-tidy.sh' contains "$VERIFY" 'bash scripts/check-tidy\.sh'
check 'U43: verify.yml no longer holds the inline tidy gate' lacks "$VERIFY" 'go mod tidy && git diff'
check 'U51: verify.yml quick still runs scripts/*_test.sh by glob' contains "$VERIFY" 'scripts/\*_test\.sh'
check 'U44: verify.yml deps calls check-deps.sh' contains "$VERIFY" 'bash scripts/check-deps\.sh'
check 'U44: verify.yml deps no longer holds "had nothing to check"' lacks "$VERIFY" 'had nothing to check'
check 'U45: fuzz.yml targets calls check-fuzz-targets.sh' contains "$FUZZ" 'bash scripts/check-fuzz-targets\.sh'
check 'U45: fuzz.yml targets holds no "|| true"' lacks "$FUZZ" '\|\| true'

# ---- gatling-canary.yml: the comparison ----------------------------------------
compare_job="$(job_of "$CANARY" compare)"
run_job="$(job_of "$CANARY" run)"
compare_run_expr="$(printf '%s\n' "$compare_job" | grep -o -- "-run '[^']*'" | head -n 1 | sed "s/^-run '//; s/'\$//")"

# A5: the -run of the compare step, with no run read and the dispatch flag set, leaves no test that
# compared anything; count must refuse the log. The packages are the ones the step names.
a5_log="$(mktemp)"
trap 'rm -f "$a5_log"' EXIT
a5_refuses() {
  [ -n "$compare_run_expr" ] || return 1
  (
    cd "$ROOT" || exit 1
    unset PARSEC_CANARY_RUNS
    PARSEC_CANARY_PARTIAL=1 go test -tags=canary -count=1 -run "$compare_run_expr" -json ./gatling/text/ ./gatling/binary/ >"$a5_log"
  ) || return 1
  # The tests were reached and skipped: a log with no test in it would be refused for another reason.
  jq -e -s 'any(.[]; .Action == "skip" and .Test != null)' "$a5_log" >/dev/null || return 1
  ! bash "$ROOT/scripts/check-canary-compare.sh" count "$a5_log" >/dev/null 2>&1
}
check 'A5: the -run of the compare step run without PARSEC_CANARY_RUNS leaves no passed test, so count refuses it' a5_refuses
check 'U47: the -run of the compare step does not select the refusal test' test -n "$compare_run_expr" -a "$(printf '%s' "$compare_run_expr" | grep -c 'RefusesAVersionBelowTheRange')" = 0
check 'U48: the compare job counts passed tests through check-canary-compare.sh count' contains_text "$compare_job" 'check-canary-compare\.sh count'
check 'U48: the compare job holds no wc -l' lacks_text "$compare_job" 'wc -l'
check 'U48: the run job still counts its own passed tests' contains_text "$run_job" 'no canary test ran'
test_step="$(step_of "$CANARY" compare 'go test -tags=canary')"
check 'U49: the go test step of compare runs only when the plan says compare == run' contains_text "$test_step" "if: steps\.plan\.outputs\.compare == 'run'"
check 'U49: count is in the same step as go test' contains_text "$test_step" 'check-canary-compare\.sh count'
check 'U49: count comes after go test in that step' count_after_go_test "$test_step"
check 'U49: the values reach the step through env:' contains_text "$test_step" 'PARSEC_CANARY_RUNS: \$\{\{ steps\.plan\.outputs\.runs \}\}'
plan_step="$(step_of "$CANARY" compare 'check-canary-compare.sh plan')"
check 'U71: the plan step is given the requested versions through env:' contains_text "$plan_step" 'VERSIONS: \$\{\{ inputs\.versions \}\}'
check 'U71: plan reads the versions, not only the directories' contains_text "$plan_step" 'check-canary-compare\.sh plan "\$GITHUB_EVENT_NAME" runs "\$VERSIONS"'
check 'U71: count is told the event' contains_text "$test_step" 'check-canary-compare\.sh count compare\.json "\$GITHUB_EVENT_NAME"'
check 'U50: the run job carries no condition on the compare decision' lacks_text "$run_job" 'steps\.plan|outputs\.compare|check-canary-compare'

# ---- the speed gate ------------------------------------------------------------
# input_of <input> — the text of one input of verify.yml.
input_of() { awk -v i="      $1:" '$0 == i { on = 1; next } on && /^      [a-z-]+:/ { exit } on && /^[a-z]/ { exit } on' "$VERIFY"; }
speed_job="$(job_of "$VERIFY" speed)"
measure_step="$(step_of "$VERIFY" speed 'check-speed.sh measure')"
judge_step="$(step_of "$VERIFY" speed 'check-speed.sh judge')"
# judged_after_measured — the measuring step stands before the judging one, and they are two.
judged_after_measured() {
  local m j
  m=$(printf '%s\n' "$speed_job" | grep -n 'check-speed\.sh measure' | head -n 1 | cut -d: -f1)
  j=$(printf '%s\n' "$speed_job" | grep -n 'check-speed\.sh judge' | head -n 1 | cut -d: -f1)
  [ -n "$m" ] && [ -n "$j" ] && [ "$j" -gt "$m" ] && [ "$measure_step" != "$judge_step" ]
}
check 'speed: it runs behind quick' contains_text "$speed_job" '^    needs: quick$'
check 'speed: only when the caller asks for it' contains_text "$speed_job" '^    if: inputs\.speed$'
check 'speed: the input is off unless asked for' contains_text "$(input_of speed)" 'default: false'
check 'speed: so is the one that lets a slowdown through' contains_text "$(input_of allow-slower)" 'default: false'
check 'speed: both codecs are measured' contains_text "$speed_job" 'codec: \[text, binary\]'
check 'speed: a slowdown in one codec does not hide the other' contains_text "$speed_job" 'fail-fast: false'
check 'speed: the merge commit comes with both parents' contains_text "$speed_job" 'fetch-depth: 2$'
check 'speed: the checkout keeps no token' contains_text "$speed_job" 'persist-credentials: false'
check 'speed: a checkout that is not a merge commit fails' contains_text "$measure_step" "git rev-parse --verify --quiet 'HEAD\^2' >/dev/null \|\| \{.*exit 1; \}"
check 'speed: the base is the first parent' contains_text "$measure_step" 'bash scripts/check-speed\.sh measure "\$CODEC" '"'HEAD\^1'"' "\$RUNNER_TEMP/speed"$'
check 'speed: the runs are judged after they are measured' judged_after_measured
check 'speed: what is judged is what was measured' contains_text "$judge_step" 'bash scripts/check-speed\.sh judge .*"\$CODEC" "\$RUNNER_TEMP/speed"$'
check 'speed: a failure is not ignored' lacks_text "$speed_job" 'continue-on-error|\|\| true'
check 'speed: neither step can be skipped' lacks_text "$measure_step$judge_step" '^ +(- )?if:'
check 'speed: the codec reaches the measuring step through env:' contains_text "$measure_step" 'CODEC: \$\{\{ matrix\.codec \}\}'
check 'speed: and the judging one' contains_text "$judge_step" 'CODEC: \$\{\{ matrix\.codec \}\}'
check 'speed: the label reaches the judging step through env:' contains_text "$judge_step" 'ALLOW: \$\{\{ inputs\.allow-slower \}\}'
check 'speed: and only then lets a slowdown through' contains_text "$judge_step" 'if \[ "\$ALLOW" = "true" \]; then args=\(--allow-slower\); fi'
check 'speed: ci.yml asks for it on a pull request only' contains "$CI" "^      speed: \\$\{\{ github\.event_name == 'pull_request' \}\}\$"
check 'speed: ci.yml passes the label on' contains "$CI" "^      allow-slower: \\$\{\{ contains\(github\.event\.pull_request\.labels\.\*\.name, 'slower'\) \}\}\$"

# ---- galaxio-cli on the code of this change --------------------------------------
cli_job="$(job_of "$VERIFY" galaxio-cli)"
check 'galaxio-cli: it runs behind quick' contains_text "$cli_job" '^    needs: quick$'
check 'galaxio-cli: on a pull request and on main alike, so a release waits for it' lacks_text "$cli_job" '^ +(- )?if:'
check 'galaxio-cli: the branch comes from the file' contains_text "$cli_job" 'ref="\$\(bash scripts/check-galaxio-cli\.sh ref\)"$'
check 'galaxio-cli: and is the one checked out' contains_text "$cli_job" '^          ref: \$\{\{ steps\.branch\.outputs\.ref \}\}$'
check 'galaxio-cli: no checkout keeps a token' test "$(grep -c 'uses: actions/checkout@' <<<"$cli_job")" = "$(grep -c 'persist-credentials: false' <<<"$cli_job")"
check 'galaxio-cli: it builds with the Go it names itself' contains_text "$cli_job" 'go-version-file: galaxio-cli/go\.mod$'
check 'galaxio-cli: the script is the gate' contains_text "$cli_job" 'run: bash scripts/check-galaxio-cli\.sh test galaxio-cli$'
check 'galaxio-cli: a failure is not ignored' lacks_text "$cli_job" 'continue-on-error|\|\| true'

# ---- the speed the documentation shows -----------------------------------------
docs_job="$(job_of "$CI" docs)"
check 'docs: ci.yml checks the speed that README.md and docs/ show' contains_text "$docs_job" 'run: bash scripts/read-speed\.sh check$'
check 'docs: on every change, for a change of README.md alone runs no gate' lacks_text "$docs_job" '^ +(- )?(if|needs|continue-on-error):'
check 'docs: verify waits for it' contains "$CI" '^    needs: \[changes, docs, gates\]$'

printf '\ngate_workflows_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
