#!/bin/bash
# Audit sheets sequentially with VLM (rate-limit safe), one call per pair
cd /tmp/audit
PROMPT='This contact sheet shows a grid of game/app brand icons. Each tile has an icon and BELOW it a small white text label with the brand/product name. Tiles are numbered 1-N in reading order (left to right, top to bottom), starting at the top-left tile of the FIRST image. For EACH tile: decide whether the icon image visually MATCHES its text label (the game/app it names). A tile is a MISMATCH when the icon clearly shows a different brand than the label says (e.g. label says "Mobile Legends" but icon shows another game logo, or the icon is a text-only shop/placeholder logo, or the icon shows a completely unrelated app). Ignore art style/quality; only flag wrong-brand icons. Answer ONLY a JSON array like [{"tile":1,"label":"...","reason":"shows X"}] listing ONLY mismatched tiles. If all match, answer []. When two images are given, continue numbering from the first image into the second image (first tile of second image is numbered N+1).'

run_pair() {
  local out=$1; shift
  local args=()
  for s in "$@"; do args+=(-i "sheet-$s.jpg"); done
  for attempt in 1 2 3; do
    z-ai vision -p "$PROMPT" "${args[@]}" -o "result-$out.json" >/dev/null 2>&1
    if [ -s "result-$out.json" ]; then return 0; fi
    sleep 3
  done
  echo "FAILED pair $out"
}

run_pair "0102" 01 02
run_pair "0304" 03 04
run_pair "0506" 05 06
run_pair "0708" 07 08
run_pair "0910" 09 10
echo ALLDONE
ls -la result-*.json
