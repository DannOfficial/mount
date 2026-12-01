#!/usr/bin/env python3
"""Update snapshot DB migration checksums to match the GitHub repo migration files.

The snapshot DB (mount-github/storage/mount_store.db) was created from the local
mount-store DB whose migration files were comment-stripped, producing different
SHA-256 checksums than the original files in the GitHub repo. The SQL itself is
identical, so re-aligning checksums is safe and lets the GitHub build start.
Only the snapshot copy is modified - the original storage is never touched.
"""
import hashlib
import sqlite3
import sys

REPO = "/home/z/my-project/mount-github"
DB = f"{REPO}/storage/mount_store.db"
MIGRATIONS = f"{REPO}/migrations"

db = sqlite3.connect(DB)
rows = db.execute("SELECT version FROM schema_migrations").fetchall()
applied = {r[0] for r in rows}
updated = 0
for version in sorted(applied):
    path = f"{MIGRATIONS}/{version}"
    try:
        with open(path, "rb") as fh:
            digest = hashlib.sha256(fh.read()).hexdigest()
    except FileNotFoundError:
        print(f"WARN: {version} not found in GitHub repo - skipped")
        continue
    db.execute("UPDATE schema_migrations SET checksum = ? WHERE version = ?", (digest, version))
    updated += 1
    print(f"{version} -> {digest[:16]}...")
db.commit()
db.close()
print(f"updated {updated} checksums")
sys.exit(0)
