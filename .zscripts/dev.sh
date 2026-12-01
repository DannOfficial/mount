#!/usr/bin/env bash
# Dev server script for mount-store (Go app) - dijalankan sebagai proses persisten.
# Loop auto-restart: jika binary mati/keluar, tunggu 2 detik lalu jalankan lagi.
#
# Live tree = /tmp/my-project (berisi storage/, .env, bin/mountstore yang paling
# baru). .env TIDAK di-sumber di sini — aplikasi memuatnya sendiri lewat godotenv
# dari cwd, sehingga isi .env tidak pernah disentuh script ini.

cd /tmp/my-project || exit 1

export PORT="${PORT:-3000}"
export APP_ENV="${APP_ENV:-production}"
export APP_URL="${APP_URL:-https://www.mountstore.my.id}"

mkdir -p /home/z/my-project/.zscripts

while true; do
  echo "[dev.sh] $(date '+%Y-%m-%d %H:%M:%S') starting mountstore on :${PORT} (live tree /tmp/my-project)"
  /tmp/my-project/bin/mountstore
  code=$?
  echo "[dev.sh] $(date '+%Y-%m-%d %H:%M:%S') mountstore exited with code $code; restarting in 2s"
  sleep 2
done
