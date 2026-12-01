#!/usr/bin/env python3
"""Investigate zero-priced (Rp0) products across seed and local DBs."""
import sqlite3

DBS = [
    ("seed(production)", "/home/z/my-project/mount-github/internal/seed/mount_store_seed.db"),
    ("local(dev)", "/home/z/my-project/mount-store/storage/mount_store.db"),
]

for label, path in DBS:
    print("=" * 64)
    print(label, "->", path)
    try:
        db = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    except Exception as e:
        print("  open error:", e)
        continue
    cols = [r[1] for r in db.execute("PRAGMA table_info(products)")]
    print("product columns:", cols)
    total = db.execute("SELECT COUNT(*) FROM products").fetchone()[0]
    print("total products:", total)
    for col in cols:
        if any(k in col.lower() for k in ("price", "stock", "cost")):
            try:
                z = db.execute(f"SELECT COUNT(*) FROM products WHERE COALESCE({col},0)=0").fetchone()[0]
                print(f"  {col}: {z} rows zero/null")
            except Exception:
                pass
    main_price = None
    for cand in ("sell_price", "price", "base_price", "harga", "reseller_price"):
        if cand in cols:
            main_price = cand
            break
    if main_price:
        cnt = db.execute(f"SELECT COUNT(*) FROM products WHERE COALESCE({main_price},0)=0").fetchone()[0]
        print(f"zero {main_price}: {cnt} products")
        for r in db.execute(f"SELECT name, slug, is_active, {main_price} FROM products WHERE COALESCE({main_price},0)=0 LIMIT 25"):
            print("   ", r)
    try:
        print("settings schema:", [r[1] for r in db.execute("PRAGMA table_info(settings)")])
        srows = db.execute(
            "SELECT key, value FROM settings WHERE key LIKE '%reseller%' OR key LIKE '%harga%' OR key LIKE '%price%' OR key LIKE '%margin%'"
        ).fetchall()
        print("settings (reseller/harga/price/margin):")
        for k, v in srows:
            print("   ", k, "=", (v[:60] if isinstance(v, str) else v))
    except Exception as e:
        print("settings err:", e)
    try:
        sp_cols = [r[1] for r in db.execute("PRAGMA table_info(supplier_products)")]
        print("supplier_products columns:", sp_cols)
        n = db.execute("SELECT COUNT(*) FROM supplier_products").fetchone()[0]
        print("supplier_products rows:", n)
    except Exception as e:
        print("supplier_products err:", e)
    db.close()
print("=" * 64)
print("seed DB md5 (github clone vs local tree):")
import hashlib
for p in (
    "/home/z/my-project/mount-github/internal/seed/mount_store_seed.db",
    "/home/z/my-project/mount-store/internal/seed/mount_store_seed.db",
):
    h = hashlib.md5(open(p, "rb").read()).hexdigest()
    print("  ", h, p)
