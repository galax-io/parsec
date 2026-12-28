#!/usr/bin/env bash
#
# ci_changes_test.sh — which change sets ci.yml takes for code (job changes, step filter).
#
# Runs the text of the step itself, taken out of the workflow, in a throwaway repository: what is
# tested is what CI runs. Hermetic: no network, no credentials.

set -uo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
CI="$ROOT/.github/workflows/ci.yml"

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

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
step="$work/filter.sh"
repo="$work/repo"

# The run block of the step whose id is filter, without its indentation.
awk '
  /^      - id: filter$/ { instep = 1; next }
  instep && /^      - / { exit }
  instep && /^        run: \|$/ { inrun = 1; next }
  inrun && /^ {0,9}[^ ]/ { exit }
  inrun { sub(/^          /, ""); print }' "$CI" >"$step"
if ! [ -s "$step" ]; then
  echo "ci_changes_test: no run block of the step filter in $CI" >&2
  exit 1
fi

export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.invalid GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.invalid
git init -q "$repo"
cd "$repo" || exit 1
mirror=specs/003-canonical-model/contracts/nfr.yaml
old="$(echo old | git hash-object -w --stdin)"
new="$(echo new | git hash-object -w --stdin)"
printf "100644 $old\t%s\n" "$mirror" README.md gatling/x.go | git update-index --add --index-info
base="$(git commit-tree "$(git write-tree)" -m base </dev/null)"

# commit_of <paths...> — a commit on top of base that writes each path; a path after "-" is removed.
commit_of() {
  local path
  git read-tree "$base"
  for path in "$@"; do
    case "$path" in
      -*) printf "0 0000000000000000000000000000000000000000\t%s\n" "${path#-}" ;;
      *) printf "100644 $new\t%s\n" "$path" ;;
    esac
  done | git update-index --add --index-info
  git commit-tree "$(git write-tree)" -p "$base" -m change </dev/null
}

# filter <event> <base ref> <pull request base> <push before> <head> — runs the step as Actions does.
filter() {
  : >"$work/output"
  EVENT_NAME=$1 BASE_REF=$2 PR_BASE=$3 PUSH_BEFORE=$4 HEAD_SHA=$5 GITHUB_OUTPUT="$work/output" \
    bash --noprofile --norc -eo pipefail "$step" >"$work/log" 2>&1
  rc=$?
  out="$(cat "$work/output")"
}
wants() { # <name> <want>
  if [ "$rc" -eq 0 ] && [ "$out" = "$2" ]; then ok "$1"; else bad "$1" "rc=$rc out=$out, wanted $2: $(tail -n 2 "$work/log")"; fi
}
# decides <name> <want> <paths...> — a pull request to main that changes these paths.
decides() {
  local name=$1 want=$2
  shift 2
  filter pull_request main "$base" "" "$(commit_of "$@")"
  wants "$name" "$want"
}

decides "A4: only the guarded mirror nfr.yaml is code" code=true "$mirror"
decides "U22: the guarded mirror together with README.md is code" code=true "$mirror" README.md
decides "U23: only README.md is not code" code=false README.md
decides "U24: only a file under docs/ is not code" code=false docs/guide.txt
decides "U25: only a file of another spec is not code" code=false specs/001-ci-release-automation/spec.md
decides "U26: only a file under .specify/ is not code" code=false .specify/memory/constitution.txt
decides "U27: documentation together with a source file is code" code=true README.md gatling/x.go
decides "only the branch of galaxio-cli is code" code=true .github/galaxio-cli.ref
decides "U28: nfr.yaml.bak alone is not code (the guarded path is a file, not a prefix)" code=false "$mirror.bak"
decides "U73: the guarded mirror moved to docs/ is code" code=true "-$mirror" docs/nfr.yaml

many=()
for i in $(seq 1 5000); do many+=("docs/some/long/path/page-$i.md"); done
decides "U70: a source file among 5000 documentation paths is code" code=true gatling/a.go "${many[@]}"
decides "U70: 5000 documentation paths alone are not code" code=false "${many[@]}"

filter push "" "" "$base" "$(commit_of "$mirror")"
wants "U74: a push that changes only the guarded mirror is code" code=true
filter push "" "" 0000000000000000000000000000000000000000 "$(commit_of README.md)"
wants "U75: a base that cannot be resolved is code" code=true

printf '\nci_changes_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
