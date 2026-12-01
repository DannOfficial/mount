#!/usr/bin/env python3
"""Write mount-store/.env from the user-provided template.
APP_SECRET is taken from the previous verified backup so existing
sessions/cookies on the live site keep validating. Never prints secrets."""
import os
import re
import stat

TEMPLATE = """APP_ENV=production
APP_URL=https://www.mountstore.my.id
APP_SECRET={secret}
PORT=3000
DB_PATH=./storage/mount_store.db
ADMIN_EMAIL=danigtps@gmail.com
ADMIN_PASSWORD=DaniGTPS01
ADMIN_NAME=Administrator
GOOGLE_CLIENT_ID=1038761696960-b3fn56rcv8ilf80kie8vcbe7a50qrei0.apps.googleusercontent.com
GOOGLE_CLIENT_SECRET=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
GOOGLE_REDIRECT_URL=https://mountstore.my.id/auth/google/callback
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=gentursy02@gmail.com
SMTP_PASSWORD=ameoaycebnemxxbg
SMTP_FROM_EMAIL=gentursy02@gmail.com
SMTP_FROM_NAME=MOUNT STORE
DIGIFLAZZ_USERNAME=rogasegK6BwW
DIGIFLAZZ_API_KEY=4e7db51d-8daa-596b-9928-77befa072ee4
DIGIFLAZZ_BASE_URL=https://api.digiflazz.com/v1
DIGIFLAZZ_WEBHOOK_SECRET=
MIRACLE_GAMING_API_KEY=
MIRACLE_GAMING_BASE_URL=
PAYMENT_MODE=live
CLOUDFLARE_TURNSTILE_SITE_KEY=0x4AAAAAAGSbz1MGSACfyqtz
CLOUDFLARE_TURNSTILE_SECRET_KEY=0x4AAAAAAGSbzwfkrgpwKZlYfkzFDwoFP8g
CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME=www.mountstore.my.id
WORKER_INTERVAL_SECONDS=30
SYNC_INTERVAL_MINUTES=60
BOT_ENABLED=false
BOT_NAME=MOUNT STORE BOT
BOT_PREFIX=!
BOT_TIMEZONE=Asia/Jakarta
BOT_AUTH_MODE=owner
BOT_PHONE_NUMBER=
BOT_OWNER_NUMBERS=
BOT_ADMIN_NUMBERS=
BOT_CURRENCY=IDR
BOT_DB=./storage/bot.db
BOT_WA_DB=./storage/whatsapp.db
BOT_AUTO_RECONNECT=true
BOT_AUTOREAD=false
BOT_DOWNLOADER_ENABLED=false
BOT_MAX_FILE_MB=16
"""

backup = open("/tmp/my-project/restore_tmp2/mount-store/.env", encoding="utf-8").read()
m = re.search(r"^APP_SECRET=(.+)$", backup, re.M)
secret = m.group(1).strip() if m else ""
if len(secret) < 32:
    raise SystemExit("backup APP_SECRET missing/short; refusing to write empty secret")

out = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                   "mount-store", ".env")
with open(out, "w", encoding="utf-8") as fh:
    fh.write(TEMPLATE.format(secret=secret))
os.chmod(out, 0o600)
print("wrote", out, os.path.getsize(out), "bytes; APP_SECRET length:", len(secret))
