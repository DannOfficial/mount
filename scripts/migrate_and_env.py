#!/usr/bin/env python3
"""Maintenance: migrate bot data (mountbot.db -> bot.db) + patch .env credentials.
Run AFTER the dev.sh tree is stopped (see restart_stack.sh)."""
import json
import os
import re
import sqlite3
import sys

OLD_BOT = "/home/z/my-project/mount-go/data/mountbot.db"
NEW_BOT = "/home/z/my-project/mount-store/storage/bot.db"
ENV_PATH = "/home/z/my-project/mount-store/.env"
OLD_ENV = "/home/z/my-project/data/old_env.txt"

# ---------- 1. migrate bot data ----------
MIGRATE_TABLES = [
    "products", "orders", "app_settings", "bot_config",
    "user_limits", "bot_groups", "plugin_state", "qris_config",
    "broadcast_log", "audit_log",
]

src = sqlite3.connect(OLD_BOT)
dst = sqlite3.connect(NEW_BOT)
migrated = {}
for table in MIGRATE_TABLES:
    try:
        src_cols = [r[1] for r in src.execute(f"PRAGMA table_info({table})")]
        dst_cols = [r[1] for r in dst.execute(f"PRAGMA table_info({table})")]
        common = [c for c in src_cols if c in dst_cols]
        if not common:
            continue
        rows = src.execute(
            f"SELECT {', '.join(common)} FROM {table}"
        ).fetchall()
        if not rows:
            continue
        placeholders = ", ".join("?" for _ in common)
        colspec = ", ".join(common)
        dst.executemany(
            f"INSERT OR REPLACE INTO {table} ({colspec}) VALUES ({placeholders})",
            rows,
        )
        migrated[table] = len(rows)
    except Exception as e:
        migrated[table] = f"ERR: {e}"
dst.commit()
print("migrated:", migrated)

# ---------- 2. patch .env with restored credentials ----------
def env_get(text, key):
    m = re.search(rf"^{key}=(.*)$", text, re.M)
    return m.group(1).strip() if m else ""


old = open(OLD_ENV).read()
env = open(ENV_PATH).read()

creds = {
    "SMTP_USERNAME": env_get(old, "SMTP_USERNAME"),
    "SMTP_PASSWORD": env_get(old, "SMTP_PASSWORD"),
    "SMTP_FROM_EMAIL": env_get(old, "SMTP_FROM_EMAIL"),
    "SMTP_FROM_NAME": env_get(old, "SMTP_FROM_NAME"),
    "DIGIFLAZZ_USERNAME": env_get(old, "DIGIFLAZZ_USERNAME"),
    "DIGIFLAZZ_API_KEY": env_get(old, "DIGIFLAZZ_API_KEY"),
    "DIGIFLAZZ_BASE_URL": env_get(old, "DIGIFLAZZ_BASE_URL"),
    "KASERA_API_KEY": env_get(old, "KASERA_API_KEY"),
    "PAYMENT_MODE": env_get(old, "PAYMENT_MODE"),
    "CLOUDFLARE_TURNSTILE_SITE_KEY": env_get(old, "CLOUDFLARE_TURNSTILE_SITE_KEY"),
    "CLOUDFLARE_TURNSTILE_SECRET_KEY": env_get(old, "CLOUDFLARE_TURNSTILE_SECRET_KEY"),
    "BOT_PHONE_NUMBER": "62895429290874",
    "BOT_OWNER_NUMBERS": "6285134745368",
    "BOT_ADMIN_NUMBERS": "6285134745368",
}

changed = []
for key, value in creds.items():
    if not value:
        continue
    pattern = rf"^{key}=.*$"
    if re.search(pattern, env, re.M):
        new_env = re.sub(pattern, f"{key}={value}", env, count=1, flags=re.M)
    else:
        new_env = env.rstrip("\n") + f"\n{key}={value}\n"
    if new_env != env:
        changed.append(key)
        env = new_env

with open(ENV_PATH, "w") as f:
    f.write(env)
print("env updated:", changed)

# verify no credential got printed into logs — only key names
print("env path:", ENV_PATH)
