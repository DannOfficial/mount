#!/usr/bin/env python3
"""Inspect a SQLite DB read-only: tables, users, key counts, migration ledger."""
import sqlite3, sys

path = sys.argv[1] if len(sys.argv) > 1 else "/home/z/my-project/mount-store/storage/mount_store.db"
con = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
try:
    tables = [r[0] for r in con.execute(
        "select name from sqlite_master where type='table' order by name")]
    print("tables:", len(tables))
    print(tables)
    for t in ("users", "products", "orders", "payment_methods", "settings"):
        if t in tables:
            try:
                print(t, "count:", con.execute(f"select count(*) from {t}").fetchone()[0])
            except Exception as e:
                print(t, "count err:", e)
    if "users" in tables:
        try:
            cols = [c[1] for c in con.execute("pragma table_info(users)")]
            print("users cols:", cols)
            sel = "id,email,name,role" if all(c in cols for c in ("id", "email", "name", "role")) else "*"
            for r in con.execute(f"select {sel} from users order by id limit 10"):
                print(" user:", r)
        except Exception as e:
            print("users err:", e)
    if "schema_migrations" in tables:
        rows = [r[0] for r in con.execute("select version from schema_migrations order by version")]
        print("migrations applied:", rows)
finally:
    con.close()
