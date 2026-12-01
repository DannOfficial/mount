#!/usr/bin/env bash
# Full maintenance: stop stack -> transplant paired WA session -> run data/env
# migration -> relaunch daemonized dev.sh. Brief downtime (~5-10s).
set -e
cd /home/z/my-project

echo "[1/5] stopping dev.sh tree..."
pkill -f '.zscripts/dev.sh' 2>/dev/null || true
pkill -f 'bin/mountstore' 2>/dev/null || true
sleep 1.5

echo "[2/5] transplanting paired WhatsApp session (62895429290874)..."
cd /home/z/my-project/mount-store/storage
if [ -f whatsapp.db ]; then
  mv whatsapp.db whatsapp.db.fresh.bak
  rm -f whatsapp.db-wal whatsapp.db-shm
fi
cp /home/z/my-project/mount-go/sessions/whatsapp.db whatsapp.db
rm -f bot.db-wal bot.db-shm mount_store.db-wal mount_store.db-shm
echo "    session transplanted: $(ls -la whatsapp.db | awk '{print $5}') bytes"

echo "[3/5] migrating bot data + .env credentials..."
python3 /home/z/my-project/scripts/migrate_and_env.py

echo "[4/5] relaunching daemonized dev.sh..."
python3 /home/z/my-project/scripts/daemonize_devsh.py
sleep 4

echo "[5/5] health check..."
curl -s http://localhost:3000/healthz && echo
curl -s "http://localhost:3000/api/v1/products?limit=1" | head -c 120 && echo
echo "DONE"
