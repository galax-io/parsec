#!/usr/bin/env bash
#
# check-tidy_test.sh — tests for scripts/check-tidy.sh.
#
# Hermetic: every case builds a tiny git tree in a temporary directory. A real `go mod tidy`
# fetches modules, so the cases that need tidy to change the tree put a stub `go` first in PATH;
# the cases that need a real tidy use a module with no dependencies. No network.

set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/check-tidy.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

export GOTOOLCHAIN=local GOFLAGS='' GOWORK=off GOPROXY=off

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

# A stub go whose `mod tidy` does what STUB_TIDY says; any other command is the real go.
real_go="$(command -v go)"
mkdir -p "$tmp/bin"
cat >"$tmp/bin/go" <<STUB
#!/usr/bin/env bash
if [ "\${1:-}" = mod ] && [ "\${2:-}" = tidy ]; then
  case "\${STUB_TIDY:-}" in
    sum) printf 'golang.org/x/crypto v0.1.0 h1:x\n' >go.sum ;;
    mod) printf '\n// tidied\n' >>go.mod ;;
  esac
  exit 0
fi
exec "$real_go" "\$@"
STUB
chmod +x "$tmp/bin/go"

git_in() { git -C "$1" -c user.name=t -c user.email=t@example.com "${@:2}"; }

# new_tree <name> <go.mod text> — a git tree holding a committed go.mod.
new_tree() {
  local d="$tmp/$1"
  mkdir -p "$d"
  printf '%s\n' "$2" >"$d/go.mod"
  git -C "$d" init -q
  git_in "$d" add go.mod
  git_in "$d" commit -q -m init
  echo "$d"
}

plain='module example.com/plain

go 1.25'

# run <stub mode> <args...> — runs the script, leaves its status in rc and its output in out.
run() {
  local mode=$1
  shift
  out="$(STUB_TIDY="$mode" PATH="$tmp/bin:$PATH" bash "$script" "$@" 2>&1)"
  rc=$?
}

# ---- A1: go.mod requires a module and go.sum is not committed -----------------
d="$(new_tree a1 'module example.com/a1

go 1.25

require golang.org/x/crypto v0.1.0')"
run sum --root "$d"
if [ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -qF '?? go.sum'; then
  ok "A1: a go.sum that tidy creates and nobody committed fails and is named"
else
  bad "A1: a go.sum that tidy creates and nobody committed fails and is named" "rc=$rc: $out"
fi

# ---- U1: tidy rewrites a tracked file -----------------------------------------
d="$(new_tree u1 "$plain")"
run mod --root "$d"
if [ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -qF ' M go.mod'; then
  ok "U1: a tidy that rewrites go.mod fails and prints its status line"
else
  bad "U1: a tidy that rewrites go.mod fails and prints its status line" "rc=$rc: $out"
fi

# ---- U2: a tree tidy leaves unchanged passes (real go) -------------------------
d="$(new_tree u2 "$plain")"
out="$(PATH="$PATH" bash "$script" --root "$d" 2>&1)"
rc=$?
[ "$rc" -eq 0 ] && ok "U2: a tree tidy leaves unchanged passes" ||
  bad "U2: a tree tidy leaves unchanged passes" "rc=$rc: $out"

# ---- U3: tidy itself fails (real go, broken go.mod) ----------------------------
d="$(new_tree u3 'this is not a go.mod')"
out="$(bash "$script" --root "$d" 2>&1 >/dev/null)"
rc=$?
if [ "$rc" -eq 1 ] && [ -n "$out" ]; then
  ok "U3: a tidy that fails exits 1 with its reason on stderr"
else
  bad "U3: a tidy that fails exits 1 with its reason on stderr" "rc=$rc stderr: $out"
fi

# ---- U4: --root that is not a git tree -----------------------------------------
d="$tmp/u4"
mkdir -p "$d"
printf '%s\n' "$plain" >"$d/go.mod"
out="$(GIT_CEILING_DIRECTORIES="$tmp" bash "$script" --root "$d" 2>&1)"
rc=$?
if [ "$rc" -eq 1 ] && [ -n "$out" ]; then
  ok "U4: a directory that is not a git tree exits 1 with an error"
else
  bad "U4: a directory that is not a git tree exits 1 with an error" "rc=$rc: $out"
fi

# ---- U5: an unknown argument ---------------------------------------------------
d="$(new_tree u5 "$plain")"
out="$(cd "$d" && bash "$script" --bogus 2>&1)"
rc=$?
[ "$rc" -eq 2 ] && ok "U5: an unknown argument exits 2" ||
  bad "U5: an unknown argument exits 2" "rc=$rc: $out"

printf '\ncheck-tidy_test: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
