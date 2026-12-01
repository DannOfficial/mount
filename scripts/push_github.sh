#!/usr/bin/env bash
# Push project MOUNT STORE ke repo GitHub private "mount".
# Prasyarat: device flow sudah dimulai (kode di .github_device_code) dan
# pengguna sudah membuka https://github.com/login/device lalu memasukkan kode.
set -u
cd /home/z/my-project

GH=/home/z/my-project/bin/gh
DEVICE_CODE=$(cat .github_device_code 2>/dev/null || echo "")
if [ -z "$DEVICE_CODE" ]; then
  echo "ERROR: .github_device_code tidak ditemukan — mulai ulang device flow."
  exit 1
fi

echo "[1/4] Menukar device code menjadi token (menunggu otorisasi jika perlu)..."
RESP=$(curl -s -X POST https://github.com/login/oauth/access_token \
  -H "Accept: application/json" \
  -d "client_id=178c6fc778ccc68e1d6a&device_code=${DEVICE_CODE}&grant_type=urn:ietf:params:oauth:grant-type:device_code")

TOKEN=$(printf '%s' "$RESP" | python3 -c "
import sys, json
try:
    d = json.load(sys.stdin)
except Exception:
    print(''); raise SystemExit
if 'access_token' in d:
    print(d['access_token'])
else:
    print('')
" 2>/dev/null)

if [ -z "$TOKEN" ]; then
  echo "ERROR: token belum tersedia. Respons: $RESP"
  echo "Kalau tertera 'authorization_pending', tunggu user menyelesaikan login dulu."
  exit 1
fi

umask 077
printf '%s' "$TOKEN" > .github-token
echo "[2/4] Token tersimpan lokal (tidak dicetak). Login gh CLI..."
printf '%s' "$TOKEN" | "$GH" auth login --hostname github.com --with-token >/dev/null 2>&1
"$GH" auth status 2>&1 | grep -a "Logged in" || true

echo "[3/4] Membuat repo private 'mount' (jika belum ada)..."
cd /home/z/my-project/release/mount
if ! "$GH" repo view mount --json name >/dev/null 2>&1; then
  "$GH" repo create mount --private --description "MOUNT STORE — web topup game + WhatsApp bot" >/dev/null 2>&1 \
    || { echo "ERROR membuat repo (mungkin sudah ada / nama dipakai)."; exit 1; }
fi

echo "[4/4] Push ke github (main)..."
git remote remove origin 2>/dev/null
"$GH" repo set-default mount >/dev/null 2>&1 || true
PUSHURL=$("$GH" repo view mount --json url -q .url 2>/dev/null)
git remote add origin "${PUSHURL}.git" 2>/dev/null || git remote set-url origin "${PUSHURL}.git"
git push -u origin main 2>&1 | grep -av "remote: Resolving deltas" | tail -5
echo "SELESAI: $PUSHURL"
