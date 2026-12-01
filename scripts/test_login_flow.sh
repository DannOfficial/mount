#!/bin/bash
# Uji alur: Google button (dari .env tertanam), login admin, cookie sesi
# bertanda tangan v1., dan sesi tetap valid setelah "cold start" (DB baru
# dari seed — mensimulasikan instance serverless baru di Vercel).
set -u
BIN=/home/z/my-project/mount-store/bin/server-new
SEED=/home/z/my-project/mount-store/internal/seed/mount_store_seed.db
T=/tmp/ms-test
PW=$(grep '^ADMIN_PASSWORD=' /home/z/my-project/mount-store/.env | cut -d= -f2-)
EMAIL=danigtps@gmail.com

mkdir -p "$T"
pkill -f 'bin/server-new' 2>/dev/null; sleep 1

start_server() {
  rm -f "$T/store.db"
  cp "$SEED" "$T/store.db"   # cold start: DB dari seed (kondisi Vercel)
  (cd "$T" && PORT=3999 BOT_ENABLED=false APP_ENV=development DB_PATH="$T/store.db" "$BIN" > "$T/server.log" 2>&1 &)
  for i in $(seq 1 20); do curl -s -o /dev/null http://localhost:3999/healthz && return 0; sleep 0.5; done
  echo "SERVER FAILED TO START"; tail -5 "$T/server.log"; exit 1
}

echo "=== [1] Start server (cold start #1) ==="
start_server && echo "server up"

echo "=== [2] Tombol Google di halaman login (kredensial dari .env TERTANAM, CWD tanpa .env) ==="
N=$(curl -s http://localhost:3999/login | grep -c "Lanjutkan dengan Google")
[ "$N" -ge 1 ] && echo "PASS: tombol 'Lanjutkan dengan Google' tampil" || { echo "FAIL: tombol Google TIDAK tampil"; tail -20 "$T/server.log"; }

echo "=== [3] Login admin ==="
curl -s -c "$T/cj" -o /dev/null -w "login POST -> %{http_code}\n" -X POST http://localhost:3999/login \
  --data-urlencode "email=$EMAIL" --data-urlencode "password=$PW" --data-urlencode "next=/admin"
COOKIE=$(grep mount_session "$T/cj" | awk '{print $NF}')
case "$COOKIE" in v1.*) echo "PASS: cookie sesi bertanda tangan (v1....)";; *) echo "FAIL: cookie bukan v1. -> ${COOKIE:0:40}";; esac

echo "=== [4] Dashboard admin (route lain, sesi harus tetap) ==="
for p in /admin /admin/products /admin/settings /admin/orders; do
  code=$(curl -s -b "$T/cj" -o /dev/null -w "%{http_code}" "http://localhost:3999$p")
  echo "  $p -> $code"
done

echo "=== [5] Simulasi COLD START Vercel (DB baru dari seed, cookie sama) ==="
pkill -f 'bin/server-new'; sleep 1
start_server && echo "server restart dengan DB baru"
for p in /admin /admin/products /admin/settings; do
  code=$(curl -s -b "$T/cj" -o /dev/null -w "%{http_code}" "http://localhost:3999$p")
  if [ "$code" = "200" ]; then echo "  PASS: $p -> $code (sesi selamat dari cold start)"; else echo "  FAIL: $p -> $code"; fi
done

echo "=== [6] Redirect /auth/google -> accounts.google.com ==="
LOC=$(curl -s -o /dev/null -w "%{redirect_url}" "http://localhost:3999/auth/google")
case "$LOC" in https://accounts.google.com*) echo "PASS: $LOC" | head -c 80; echo;; *) echo "FAIL: $LOC";; esac

pkill -f 'bin/server-new' 2>/dev/null
echo "=== SELESAI ==="
