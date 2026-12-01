#!/usr/bin/env python3
"""Create the MOUNT STORE admin account directly in the database.

admin@mountstore.id / DaniGTPS01 — role admin, email pre-verified, using the
same argon2id password format as the Go server (internal/security/password.go).
Idempotent: updates role/verification/password if the account already exists.
"""
import base64
import os
import sqlite3
import sys
import uuid
from datetime import datetime
from getpass import getpass

try:
    from argon2.low_level import Type, hash_secret_raw
except ImportError:
    os.system(f"{sys.executable} -m pip install -q argon2-cffi")
    from argon2.low_level import Type, hash_secret_raw

import secrets

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
EMAIL = "admin@mountstore.id"
PASSWORD = "DaniGTPS01"
NAME = "Mount Administrator"

salt = secrets.token_bytes(16)
raw = hash_secret_raw(secret=PASSWORD.encode(), salt=salt, time_cost=1, memory_cost=65536, parallelism=4, hash_len=32, type=Type.ID)
encoded = "$argon2id$v=19$m=65536,t=1,p=4$%s$%s" % (
    base64.b64encode(salt).decode().rstrip("="),
    base64.b64encode(raw).decode().rstrip("="),
)

now = datetime.utcnow().strftime("%Y-%m-%d %H:%M:%S")
con = sqlite3.connect(DB)
cur = con.cursor()
cur.execute("SELECT id, role FROM users WHERE email = ?", (EMAIL,))
row = cur.fetchone()
if row:
    user_id, role = row
    cur.execute(
        "UPDATE users SET name=?, password_hash=?, role='admin', status='active', email_verified=1, updated_at=? WHERE id=?",
        (NAME, encoded, now, user_id))
    print(f"updated existing user {user_id} (was role={role}) -> admin")
else:
    user_id = str(uuid.uuid4())
    referral = "MOUNT" + uuid.uuid4().hex[:4].upper()
    cur.execute(
        """INSERT INTO users(id, name, email, password_hash, role, status, email_verified, balance, referral_code, created_at, updated_at)
           VALUES(?,?,?,?,'admin','active',1,0,?,?,?)""",
        (user_id, NAME, EMAIL, encoded, referral, now, now))
    print(f"created admin user {user_id}")
con.commit()

cur.execute("SELECT id, email, role, status, email_verified FROM users WHERE email=?", (EMAIL,))
print("final row:", cur.fetchone())
con.close()
