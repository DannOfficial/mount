#!/usr/bin/env python3
"""Verify mount-store/.env values match the values the user provided (no secrets printed).
Prints only PASS/FAIL per key and a masked fingerprint."""
import os, sys, hashlib

ENV = "/home/z/my-project/mount-store/.env"

expected = {
    "APP_ENV": "production",
    "APP_URL": "https://www.mountstore.my.id",
    "PORT": "3000",
    "DB_PATH": "./storage/mount_store.db",
    "ADMIN_EMAIL": "danigtps@gmail.com",
    "ADMIN_PASSWORD": "DaniGTPS01",
    "ADMIN_NAME": "Administrator",
    "GOOGLE_CLIENT_ID": "1038761696960-b3fn56rcv8ilf80kie8vcbe7a50qrei0.apps.googleusercontent.com",
    "GOOGLE_CLIENT_SECRET": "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",
    "GOOGLE_REDIRECT_URL": "https://mountstore.my.id/auth/google/callback",
    "SMTP_HOST": "smtp.gmail.com",
    "SMTP_PORT": "587",
    "SMTP_USERNAME": "gentursy02@gmail.com",
    "SMTP_PASSWORD": "ameoaycebnemxxbg",
    "SMTP_FROM_EMAIL": "gentursy02@gmail.com",
    "SMTP_FROM_NAME": "MOUNT STORE",
    "DIGIFLAZZ_USERNAME": "rogasegK6BwW",
    "DIGIFLAZZ_API_KEY": "4e7db51d-8daa-596b-9928-77befa072ee4",
    "DIGIFLAZZ_BASE_URL": "https://api.digiflazz.com/v1",
    "PAYMENT_MODE": "live",
    "CLOUDFLARE_TURNSTILE_SITE_KEY": "0x4AAAAAAGSbz1MGSACfyqtz",
    "CLOUDFLARE_TURNSTILE_SECRET_KEY": "0x4AAAAAAGSbzwfkrgpwKZlYfkzFDwoFP8g",
    "CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME": "www.mountstore.my.id",
    "WORKER_INTERVAL_SECONDS": "30",
    "SYNC_INTERVAL_MINUTES": "60",
    "BOT_ENABLED": "false",
    "BOT_NAME": "MOUNT STORE BOT",
    "BOT_PREFIX": "!",
    "BOT_TIMEZONE": "Asia/Jakarta",
    "BOT_AUTH_MODE": "owner",
    "BOT_CURRENCY": "IDR",
    "BOT_DB": "./storage/bot.db",
    "BOT_WA_DB": "./storage/whatsapp.db",
    "BOT_AUTO_RECONNECT": "true",
    "BOT_AUTOREAD": "false",
    "BOT_DOWNLOADER_ENABLED": "false",
    "BOT_MAX_FILE_MB": "16",
}

cur = {}
for line in open(ENV):
    line = line.strip()
    if not line or line.startswith("#") or "=" not in line:
        continue
    k, v = line.split("=", 1)
    cur[k.strip()] = v.strip()

ok = bad = 0
for k, want in expected.items():
    got = cur.get(k)
    if got == want:
        ok += 1
    else:
        bad += 1
        fp = lambda s: (hashlib.sha256((s or "").encode()).hexdigest()[:8] + f"/len{len(s or '')}") if s else "EMPTY"
        print(f"DIFF {k}: want(fp={fp(want)}) got(fp={fp(got)})")

# critical extras
sec = cur.get("APP_SECRET", "")
print(f"APP_SECRET: len={len(sec)} (>=32: {len(sec)>=32})")
missing = [k for k in expected if k not in cur]
print("missing keys:", missing or "none")
print(f"RESULT: {ok} match, {bad} differ")
