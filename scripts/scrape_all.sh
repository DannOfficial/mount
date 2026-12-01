#!/usr/bin/env bash
# Robust product scraper: restarts scrape_popstate.py until all 399 brands
# are captured. The script itself resumes from the saved JSON each run.
cd /home/z/my-project/scripts
for i in $(seq 1 40); do
  N=$(python3 -c "import json;print(len(json.load(open('/tmp/miracle_data/produk_all.json'))))" 2>/dev/null || echo 0)
  echo "[wrapper] run #$i — sudah $N brand"
  if [ "$N" -ge 399 ]; then
    echo "[wrapper] selesai: $N brand"
    break
  fi
  timeout 240 python3 scrape_popstate.py >> /tmp/scrape_log.txt 2>&1
  sleep 3
done
N=$(python3 -c "import json;print(len(json.load(open('/tmp/miracle_data/produk_all.json'))))" 2>/dev/null || echo 0)
echo "[wrapper] final: $N brand"
