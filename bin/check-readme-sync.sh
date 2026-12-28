#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0
# LUCX: structural parity check — root README.md vs docs/readme/README.*.md.
# Text-only, no build. Fails when a locale drifts from the source of truth.
set -euo pipefail

cd "$(dirname "$0")/.."

ROOT="README.md"
fail=0

metrics() {
  # $1 = file; prints "h2 h3 details table_rows versions(hook)" space-separated
  awk '
    /^## /    {h2++}
    /^### /   {h3++}
    /<details>/  {d++}
    /^(\|)/   {t++}
    {while (match($0, /v[0-9]+\.[0-9]+(\.[0-9]+)?/)) {v[substr($0, RSTART, RLENGTH)]++; $0 = substr($0, RSTART+RLENGTH)}}
    END {
      printf "%d %d %d %d", h2+0, h3+0, d+0, t+0
      for (k in v) printf " %s=%d", k, v[k]
      print ""
    }
  ' "$1"
}

root_metrics=$(metrics "$ROOT")
echo "root: $root_metrics"

for loc in docs/readme/README.*.md; do
  loc_metrics=$(metrics "$loc")
  if [ "$root_metrics" = "$loc_metrics" ]; then
    echo "OK   $loc"
  else
    echo "DRIFT $loc"
    echo "  root: $root_metrics"
    echo "  loc : $loc_metrics"
    fail=1
  fi
  if ! grep -q "LUCX-HOOK" "$loc"; then
    echo "DRIFT $loc — missing LUCX-HOOK comment"
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  echo ""
  echo "README locales are out of sync with $ROOT."
  echo "Update each docs/readme/README.*.md: same sections, same tables (row counts),"
  echo "same version claims, same <details> blocks as the root README."
  exit 1
fi
echo "README locales in sync."
