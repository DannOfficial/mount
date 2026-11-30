#!/usr/bin/env bash
# MOUNT STORE asset pipeline (Rust + sync).
#
# 1. tools/perf/mount-assets (Rust) minifies CSS and writes max-level .gz
#    copies of every text asset under web/static.
# 2. Syncs web/static -> public/static so the Vercel edge serves the exact
#    same bytes as the embedded Go filesystem (a past deploy served a stale
#    public/ copy — this script makes that class of bug impossible).
# 3. Writes web/static/asset-manifest.json with SHA-256 hashes + sizes.
#
# Run before every deploy / commit. --check mode verifies freshness in CI.
set -euo pipefail
cd "$(dirname "$0")/.."

TOOL="tools/perf/mount-assets/target/release/mount-assets"
if [ ! -x "$TOOL" ]; then
  echo "[assets] release binary missing; building with cargo..."
  (cd tools/perf/mount-assets && cargo build --release)
fi

if [ "${1:-}" = "--check" ]; then
  "$TOOL" web/static --check
  echo "[assets] check complete"
  exit 0
fi

"$TOOL" web/static --out web/static/asset-manifest.json

# Sync processed static tree to public/ for Vercel edge delivery.
mkdir -p public/static
rsync -a --delete web/static/ public/static/
rm -f public/static/asset-manifest.json
cp web/static/asset-manifest.json public/static/asset-manifest.json

echo "[assets] web/static -> public/static synced ($(find public/static -type f | wc -l) files)"
