#!/bin/bash
# Audit pairs of sheets in parallel with VLM
cd /tmp/audit
PROMPT='This contact sheet shows a grid of game/app brand icons. Each tile has an icon and BELOW it a small white text label with the brand/product name. Tiles are numbered 1-N in reading order (left to right, top to bottom), starting at the top-left tile. For EACH tile: decide whether the icon image visually MATCHES its text label (the game/app it names). A tile is a MISMATCH when the icon clearly shows a different brand than the label says (e.g. label says "Mobile Legends" but icon shows another game logo, or the icon is a text-only shop/placeholder logo, or the icon shows a completely unrelated app). Ignore art style/quality; only flag wrong-brand icons. Answer ONLY a JSON array like [{"tile":1,"label":"...","reason":"shows X"}] listing ONLY mismatched tiles. If all match, answer [].'

for pair in "01 02" "03 04" "05 06" "07 08" "09 10" "11"; do
  set -- $pair
  args=""
  for s in $pair; do args="$args -i sheet-$s.jpg"; done
  (
    z-ai vision -p "$PROMPT" $args -o result-$pair.json >/dev/null 2>&1
  ) &
done
wait
echo DONE
