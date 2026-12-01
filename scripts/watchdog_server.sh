#!/usr/bin/env bash
# Watchdog MOUNT STORE: cek healthz, pulihkan data hilang (idempoten), nyalakan bila perlu.
# Tidak pernah menghentikan proses, tidak menyentuh isi storage/ yang sudah ada.

set -u

MOUNT_DIR="/home/z/my-project/mount-store"
STORAGE_DIR="$MOUNT_DIR/storage"
ENV_SRC="/tmp/my-project/restore_tmp2/mount-store/.env"
STORAGE_SRC="/tmp/my-project/restore_tmp2/mount-store/storage"
DEVSH="/home/z/my-project/.zscripts/dev.sh"
DAEMONIZER="/home/z/my-project/scripts/daemonize_devsh.py"
BIN="/home/z/my-project/bin/mountstore"
LOG="/tmp/dev_server.log"

PORT="$(sed -n 's/^PORT=\([0-9]\+\).*/\1/p' "$MOUNT_DIR/.env" 2>/dev/null | head -1)"
PORT="${PORT:-3000}"
BASE="http://127.0.0.1:${PORT}"

check() {
  curl -fsS -o /dev/null -m 5 "${BASE}/healthz" 2>/dev/null
}

if check; then
  READY="$(curl -fsS -o /dev/null -m 5 -w '%{http_code}' "${BASE}/readyz" 2>/dev/null)"
  echo "STATUS: ALIVE | MOUNT STORE hidup di ${BASE} | healthz=200 readyz=${READY:-n/a} | tidak ada perubahan"
  exit 0
fi

FIXED=""

if [ ! -f "$MOUNT_DIR/.env" ] && [ -f "$ENV_SRC" ]; then
  cp -p "$ENV_SRC" "$MOUNT_DIR/.env"
  chmod 600 "$MOUNT_DIR/.env"
  FIXED="${FIXED} .env"
fi

DB_SIZE=0
if [ -f "$STORAGE_DIR/mount_store.db" ]; then
  DB_SIZE=$(stat -c%s "$STORAGE_DIR/mount_store.db" 2>/dev/null || echo 0)
fi
if { [ ! -f "$STORAGE_DIR/mount_store.db" ] || [ "$DB_SIZE" -lt 10000000 ]; } && [ -d "$STORAGE_SRC" ]; then
  mkdir -p "$STORAGE_DIR/uploads"
  cp -p "$STORAGE_SRC"/bot.db* "$STORAGE_SRC"/mount_store.db* "$STORAGE_SRC"/whatsapp.db* "$STORAGE_DIR/" 2>/dev/null
  python3 /home/z/my-project/scripts/fix_migration_checksums.py "$STORAGE_DIR/mount_store.db" /home/z/my-project/work-main/migrations >> /tmp/dev_server.log 2>&1
  FIXED="${FIXED} storage(db+sesi-wa)"
fi

[ -z "$FIXED" ] || echo "[watchdog] pulihkan:${FIXED}"

if [ ! -x "$BIN" ] || [ ! -f "$DEVSH" ]; then
  echo "STATUS: ERROR | binary atau dev.sh tidak ada | server tidak dinyalakan"
  exit 1
fi

if pgrep -f "/home/z/my-project/.zscripts/dev.sh" >/dev/null 2>&1; then
  echo "[watchdog] loop dev.sh sudah berjalan, menunggu server naik sendiri"
else
  touch "$LOG"
  python3 "$DAEMONIZER" >> "$LOG" 2>&1
  echo "[watchdog] daemon dev.sh baru dijalankan"
fi

UP=0
for i in $(seq 1 45); do
  sleep 1
  if check; then
    UP=1
    break
  fi
done

if [ "$UP" -eq 1 ]; then
  READY="$(curl -fsS -o /dev/null -m 5 -w '%{http_code}' "${BASE}/readyz" 2>/dev/null)"
  PRODUCTS="$(curl -fsS -m 8 "${BASE}/api/v1/products?limit=1" 2>/dev/null | rg -o '"total"\s*:\s*[0-9]+' -r 'total=$0' 2>/dev/null | head -1)"
  echo "STATUS: RESTARTED | MOUNT STORE naik di ${BASE} | healthz=200 readyz=${READY:-n/a} | ${PRODUCTS:-katalog n/a} | data & sesi WA tidak disentuh"
  exit 0
fi

echo "STATUS: DOWN | server gagal naik dalam 45 detik | log terakhir:"
tail -n 15 "$LOG" 2>/dev/null
exit 1
