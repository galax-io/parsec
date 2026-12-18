#!/usr/bin/env bash
#
# Hermetic tests for scripts/check-tidy.sh.

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/check-tidy.sh"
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

# Stub `go` that creates an untracked go.sum on `go mod tidy`.
make_repo() {
  local dir="$1"
  mkdir -p "$dir"
  git -C "$dir" init -q
  git -C "$dir" config user.email "test@example.com"
  git -C "$dir" config user.name "Test"
  printf 'module example.com/test\n\ngo 1.25\n' >"$dir/go.mod"
  git -C "$dir" add go.mod
  git -C "$dir" commit -q -m "init"
}

# Case 1: clean tree after `go mod tidy` passes.
repo_clean="$tmp/clean"
make_repo "$repo_clean"
stub_clean="$tmp/bin-clean"
mkdir -p "$stub_clean"
cat >"$stub_clean/go" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
chmod +x "$stub_clean/go"

if (cd "$repo_clean" && PATH="$stub_clean:$PATH" bash "$SCRIPT") >"$tmp/out" 2>&1; then
  ok "clean tree passes"
else
  bad "clean tree failed: $(cat "$tmp/out")"
fi

# Case 2: untracked go.sum created by `go mod tidy` fails and names go.sum.
repo_dirty="$tmp/dirty"
make_repo "$repo_dirty"
stub_dirty="$tmp/bin-dirty"
mkdir -p "$stub_dirty"
cat >"$stub_dirty/go" <<'EOF'
#!/usr/bin/env bash
if [ "${1:-}" = "mod" ] && [ "${2:-}" = "tidy" ]; then
  printf 'example.com/dep v1.0.0 h1:abc=\n' > go.sum
fi
exit 0
EOF
chmod +x "$stub_dirty/go"

if (cd "$repo_dirty" && PATH="$stub_dirty:$PATH" bash "$SCRIPT") >"$tmp/out" 2>&1; then
  bad "untracked go.sum should fail"
elif grep -q '?? go.sum' "$tmp/out"; then
  ok "untracked go.sum fails and reports status"
else
  bad "untracked go.sum failed without reporting '?? go.sum': $(cat "$tmp/out")"
fi

# Case 3: modified tracked file after `go mod tidy` fails.
repo_mod="$tmp/mod"
make_repo "$repo_mod"
stub_mod="$tmp/bin-mod"
mkdir -p "$stub_mod"
cat >"$stub_mod/go" <<'EOF'
#!/usr/bin/env bash
if [ "${1:-}" = "mod" ] && [ "${2:-}" = "tidy" ]; then
  printf '\n// touched\n' >> go.mod
fi
exit 0
EOF
chmod +x "$stub_mod/go"

if (cd "$repo_mod" && PATH="$stub_mod:$PATH" bash "$SCRIPT") >"$tmp/out" 2>&1; then
  bad "modified go.mod should fail"
elif grep -q 'go.mod' "$tmp/out"; then
  ok "modified go.mod fails and reports status"
else
  bad "modified go.mod failed without reporting go.mod: $(cat "$tmp/out")"
fi

printf 'check-tidy_test: %d passed, %d failed\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
