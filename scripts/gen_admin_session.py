#!/usr/bin/env python3
"""Buat cookie sesi admin stateless (format signed session v1) untuk pengujian lokal.
Hanya untuk QA di localhost — tidak mengubah database."""
import base64
import hashlib
import hmac
import json
import sqlite3
import sys
import time

ENV = "/tmp/my-project/.env"
DB = "/tmp/my-project/storage/mount_store.db"


def read_env_key(key):
    with open(ENV) as fh:
        for line in fh:
            line = line.strip()
            if line.startswith(key + "="):
                return line.split("=", 1)[1].strip().strip('"').strip("'")
    return ""


def b64(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()


def main():
    secret = read_env_key("APP_SECRET")
    email = sys.argv[1] if len(sys.argv) > 1 else "danigtps@gmail.com"
    db = sqlite3.connect(DB)
    row = db.execute("SELECT id, role FROM users WHERE lower(email)=?", (email.lower(),)).fetchone()
    if not row:
        print("user not found", file=sys.stderr)
        sys.exit(1)
    uid, role = row
    payload = {"t": "qa-local-session", "u": uid, "c": "qa-local-csrf", "x": int(time.time()) + 24 * 3600}
    body = b64(json.dumps(payload).encode())
    mac = hmac.new(secret.encode(), ("mount_session_v1" + body).encode(), hashlib.sha256).digest()
    cookie = "v1." + body + "." + b64(mac)
    with open("/tmp/admin_cookie.txt", "w") as fh:
        fh.write(cookie)
    with open("/tmp/admin_csrf.txt", "w") as fh:
        fh.write("qa-local-csrf")
    print(f"admin cookie saved (uid={uid} role={role})")


if __name__ == "__main__":
    main()
