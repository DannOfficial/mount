#!/usr/bin/env bash
# Dev server script for mount-store (Go app) - dijalankan sebagai proses persisten.
# Loop auto-restart: jika binary mati/keluar, tunggu 2 detik lalu jalankan lagi.
# Semua kredensial (DigiFlazz, Kasera, SMTP, admin bootstrap) dimuat dari
# /home/z/my-project/mount-store/.env — JANGAN hardcode di sini.

cd /home/z/my-project/mount-store

# muat .env sebagai environment variables
set -a
source /home/z/my-project/mount-store/.env
set +a

export PORT="${PORT:-3000}"
export APP_ENV="${APP_ENV:-production}"
export APP_URL="${APP_URL:-http://localhost:3000}"

mkdir -p /home/z/my-project/.zscripts

while true; do
  echo "[dev.sh] $(date '+%Y-%m-%d %H:%M:%S') starting mountstore on :${PORT}"
  /home/z/my-project/bin/mountstore
  code=$?
  echo "[dev.sh] $(date '+%Y-%m-%d %H:%M:%S') mountstore exited with code $code; restarting in 2s"
  sleep 2
done
