#!/usr/bin/env bash
#
# check-changes.sh — classify a newline-separated list of changed paths from stdin
# as `code=true` or `code=false`. Files under specs/ guarded by a gate count as code.

set -euo pipefail

changed="$(cat)"
if [ -z "$changed" ]; then
  echo "code=true"
  exit 0
fi

# Files under specs/ that a gate checks directly (e.g. mirrored contracts).
if printf '%s\n' "$changed" | grep -qxF 'specs/003-canonical-model/contracts/nfr.yaml'; then
  echo "code=true"
  exit 0
fi

if printf '%s\n' "$changed" | grep -qvE '(\.md$|^docs/|^specs/|^\.specify/)'; then
  echo "code=true"
else
  echo "code=false"
fi
