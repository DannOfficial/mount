#!/usr/bin/env python3
"""Rebuild /home/z/my-project/mount-store/.env setelah sandbox recycle.
- Kredensial sesuai permintaan user (DigiFlazz, SMTP, Cloudflare, Kasera)
- Google OAuth dari client_secret JSON di upload/
- ADMIN bootstrap: danigtps@gmail.com / DaniGTPS01
Tidak mengubah kode, hanya membuat file .env + direktori storage.
"""
import json, secrets, os

MS = "/home/z/my-project/mount-store"
UPLOAD = "/home/z/my-project/upload"

# --- Google OAuth dari client_secret ---
client_id, client_secret = "", ""
for fn in os.listdir(UPLOAD):
    if fn.startswith("client_secret_") and fn.endswith(".json"):
        with open(os.path.join(UPLOAD, fn)) as f:
            d = json.load(f)
        if "installed" in d:
            client_id = d["installed"].get("client_id", "")
            client_secret = d["installed"].get("client_secret", "")
        elif "web" in d:
            client_id = d["web"].get("client_id", "")
            client_secret = d["web"].get("client_secret", "")
        print(f"[oauth] ditemukan: {fn} -> client_id={client_id[:20]}...")
        break

app_secret = secrets.token_hex(32)

env = f"""APP_ENV=production
APP_URL=https://mountstore.my.id
APP_SECRET={app_secret}
PORT=3000
DB_PATH=./storage/mount_store.db
TRUST_PROXY=true
TRUSTED_PROXY_CIDRS=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.1/32

ADMIN_EMAIL=danigtps@gmail.com
ADMIN_PASSWORD=DaniGTPS01
ADMIN_NAME=Mount Administrator

GOOGLE_CLIENT_ID={client_id}
GOOGLE_CLIENT_SECRET={client_secret}
GOOGLE_REDIRECT_URL=https://mountstore.my.id/auth/google/callback

SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=gentursy02@gmail.com
SMTP_PASSWORD=ameo ayce bnem xxbg
SMTP_FROM_EMAIL=gentursy02@gmail.com
SMTP_FROM_NAME=MOUNT STORE
SMTP_EMAIL=gentursy02@gmail.com
SMTP_PASS=ameo ayce bnem xxbg

DIGIFLAZZ_USERNAME=rogasegK6BwW
DIGIFLAZZ_API_KEY=4e7db51d-8daa-596b-9928-77befa072ee4
DIGIFLAZZ_PRODUCTION_KEY=4e7db51d-8daa-596b-9928-77befa072ee4
DIGIFLAZZ_DEVELOPMENT_APIKEY=dev-f12b9220-d42e-11f1-9a36-eb1350f60a26
DIGIFLAZZ_BASE_URL=https://api.digiflazz.com/v1
DIGIFLAZZ_WEBHOOK_SECRET=

MIRACLE_GAMING_API_KEY=
MIRACLE_GAMING_BASE_URL=

KASERA_API_KEY=kp_live_lVjo9l8fuunJLh5I27LkV_qoaRXd6pRB-PMOdVEhzLc
KASERA_APIKEY=kp_live_lVjo9l8fuunJLh5I27LkV_qoaRXd6pRB-PMOdVEhzLc
KASERA_BASE_URL=
KASERA_WEBHOOK_SECRET=

CLOUDFLARE_TURNSTILE_SITE_KEY=0x4AAAAAAGSbz1MGSACfyqtz
CLOUDFLARE_TURNSTILE_SECRET_KEY=0x4AAAAAAGSbzwfkrgpwKZlYfkzFDwoFP8g
CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME=mountstore.my.id,dtstore.my.id,localhost,127.0.0.1
CLOUDFLARE_SITE_KEY=0x4AAAAAAGSbz1MGSACfyqtz
CLOUDFLARE_SECRET_KEY=0x4AAAAAAGSbzwfkrgpwKZlYfkzFDwoFP8g

PAYMENT_MODE=live
WORKER_INTERVAL_SECONDS=30
SYNC_INTERVAL_MINUTES=60

# ---- Bot WhatsApp terintegrasi ----
BOT_ENABLED=true
BOT_NAME="Mount Store"
BOT_PREFIX=^[./!#$%&?]
BOT_TIMEZONE=Asia/Jakarta
BOT_AUTH_MODE=pairing
BOT_PHONE_NUMBER=
BOT_OWNER_NUMBERS=
BOT_ADMIN_NUMBERS=
BOT_CURRENCY=IDR
BOT_DB=storage/bot.db
BOT_WA_DB=storage/whatsapp.db
BOT_AUTO_RECONNECT=true
BOT_AUTOREAD=false
BOT_DOWNLOADER_ENABLED=false
BOT_MAX_FILE_MB=20
"""

os.makedirs(f"{MS}/storage", exist_ok=True)
with open(f"{MS}/.env", "w") as f:
    f.write(env)
os.chmod(f"{MS}/.env", 0o600)
print(f"[ok] .env ditulis ({len(env)} bytes), APP_SECRET di-generate baru, storage/ siap")
