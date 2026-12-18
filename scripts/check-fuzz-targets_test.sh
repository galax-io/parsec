#!/usr/bin/env bash
#
# Hermetic tests for scripts/check-fuzz-targets.sh using a stub `go` binary.

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/check-fuzz-targets.sh"
PASS=0
FAIL=0

ok() {
  PASS=$((PASS + 1))
  printf 'ok   - %s\n' "$1"
}

bad() {
  FAIL=$((FAIL + 1))
  printf 'FAIL - %s\n' "$1" >&2
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Case 1: one package has a fuzz target, another fails `go test -list` -> must fail.
bin_fail="$tmp/bin-fail"
mkdir -p "$bin_fail"
cat >"$bin_fail/go" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = "list" ]; then
  printf 'github.com/galax-io/parsec/pkg/a\ngithub.com/galax-io/parsec/pkg/b\n'
  exit 0
fi
if [ "$1" = "test" ] && [ "$4" = "github.com/galax-io/parsec/pkg/a" ]; then
  printf 'FuzzAlpha\n'
  exit 0
fi
echo "build failed in pkg/b" >&2
exit 1
EOF
chmod +x "$bin_fail/go"

if PATH="$bin_fail:$PATH" bash "$SCRIPT" >"$tmp/out" 2>&1; then
  bad "failing go test -list should fail"
else
  ok "failing go test -list fails instead of dropping the package"
fi

# Case 2: all packages succeed, none has a fuzz target -> must fail.
bin_empty="$tmp/bin-empty"
mkdir -p "$bin_empty"
cat >"$bin_empty/go" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = "list" ]; then
  printf 'github.com/galax-io/parsec/pkg/a\n'
  exit 0
fi
printf 'ok  \tgithub.com/galax-io/parsec/pkg/a\t0.001s\n'
exit 0
EOF
chmod +x "$bin_empty/go"

if PATH="$bin_empty:$PATH" bash "$SCRIPT" >"$tmp/out" 2>&1; then
  bad "empty fuzz matrix should fail"
elif grep -q 'no Fuzz target found' "$tmp/out"; then
  ok "empty fuzz matrix fails with message"
else
  bad "empty fuzz matrix failed with unexpected output: $(cat "$tmp/out")"
fi

# Case 3: one package has no fuzz targets, another has FuzzAlpha -> JSON matrix.
bin_ok="$tmp/bin-ok"
mkdir -p "$bin_ok"
cat >"$bin_ok/go" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = "list" ]; then
  printf 'github.com/galax-io/parsec/pkg/a\ngithub.com/galax-io/parsec/pkg/b\n'
  exit 0
fi
if [ "$1" = "test" ] && [ "$4" = "github.com/galax-io/parsec/pkg/b" ]; then
  printf 'FuzzAlpha\n'
  exit 0
fi
printf 'ok  \t%s\t0.001s\n' "$4"
exit 0
EOF
chmod +x "$bin_ok/go"

if out="$(PATH="$bin_ok:$PATH" bash "$SCRIPT" 2>&1)"; then
  want='[{"package":"github.com/galax-io/parsec/pkg/b","target":"FuzzAlpha"}]'
  got="$(printf '%s' "$out" | jq -c .)"
  if [ "$got" = "$want" ]; then
    ok "valid fuzz targets return expected JSON matrix"
  else
    bad "unexpected matrix: got $got, want $want"
  fi
else
  bad "valid fuzz targets failed: $out"
fi

printf 'check-fuzz-targets_test: %d passed, %d failed\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
