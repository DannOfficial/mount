#!/usr/bin/env bash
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

mkdir -p public/static
rsync -a --delete web/static/ public/static/
rm -f public/static/asset-manifest.json
cp web/static/asset-manifest.json public/static/asset-manifest.json

echo "[assets] web/static -> public/static synced ($(find public/static -type f | wc -l) files)"
