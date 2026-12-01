#!/usr/bin/env python3
import sqlite3, hashlib, os, sys

DB = sys.argv[1] if len(sys.argv) > 1 else "/home/z/my-project/mount-store/storage/mount_store.db"
MIGDIR = sys.argv[2] if len(sys.argv) > 2 else "/home/z/my-project/work-main/migrations"
if not os.path.exists(DB):
    print("db tidak ada:", DB)
    sys.exit(0)
con = sqlite3.connect(DB, timeout=30)
try:
    rows = con.execute("SELECT version, checksum FROM schema_migrations").fetchall()
except Exception as exc:
    print("ledger belum ada:", exc)
    sys.exit(0)
changed = 0
for name, old in rows:
    path = os.path.join(MIGDIR, name)
    if not os.path.exists(path):
        continue
    new = hashlib.sha256(open(path, "rb").read()).hexdigest()
    if new != old:
        con.execute("UPDATE schema_migrations SET checksum=? WHERE version=?", (new, name))
        changed += 1
con.commit()
con.close()
print(f"checksum disesuaikan: {changed}")
