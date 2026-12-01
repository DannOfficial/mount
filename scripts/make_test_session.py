#!/usr/bin/env python3
"""Buat cookie sesi bertanda tangan untuk pengujian lokal MOUNT STORE.

Menghasilkan:
1. token acak (hex 32 byte) -> baris sesi di tabel sessions (mode server)
2. cookie mount_session format v1.<payload>.<hmac> (persis middleware baru)

Pemakaian:
  python3 make_test_session.py <user_id> [--no-db-row]
Output: nilai cookie siap pakai untuk header Cookie.
"""
import hashlib, hmac, json, secrets, sqlite3, sys, time, base64, re

ENV_PATH = "/home/z/my-project/mount-store/.env"
DB_PATH = "/home/z/my-project/mount-store/storage/mount_store.db"

def env(key):
    with open(ENV_PATH) as fh:
        for line in fh:
            m = re.match(rf"^{key}=(.*)$", line.strip())
            if m:
                return m.group(1)
    return None

user_id = sys.argv[1]
insert_row = "--no-db-row" not in sys.argv

secret = env("APP_SECRET") or ""
token = secrets.token_hex(32)
csrf = secrets.token_hex(24)
expires = int(time.time()) + 3600

payload = {"t": token, "u": user_id, "c": csrf, "x": expires}
body = base64.urlsafe_b64encode(json.dumps(payload, separators=(",", ":")).encode()).decode().rstrip("=")
mac = base64.urlsafe_b64encode(
    hmac.new(secret.encode(), ("mount_session_v1" + body).encode(), hashlib.sha256).digest()
).decode().rstrip("=")
cookie = f"v1.{body}.{mac}"

if insert_row:
    db = sqlite3.connect(DB_PATH)
    token_hash = hashlib.sha256(token.encode()).hexdigest()
    db.execute(
        "INSERT INTO user_sessions(id, user_id, token_hash, csrf_token, expires_at, created_at, ip_address, user_agent)"
        " VALUES(?,?,?,?,?,?,?,?)",
        ("test-" + secrets.token_hex(6), user_id, token_hash, csrf,
         time.strftime("%Y-%m-%d %H:%M:%S", time.gmtime(expires)),
         time.strftime("%Y-%m-%d %H:%M:%S", time.gmtime()), "127.0.0.1", "test"),
    )
    db.commit()
    db.close()
    print("MODE: dengan baris DB (server mode)")
else:
    print("MODE: stateless TANPA baris DB (simulasi cold-start Vercel)")
print(cookie)
