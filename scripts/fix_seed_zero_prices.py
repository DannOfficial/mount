#!/usr/bin/env python3
"""Fix Rp0 special products in the repo seed DB.

Sets:
- reseller-plan-product -> selling_price = settings reseller_plan_price (100000)
- wallet-topup-product  -> selling_price = settings wallet_topup_min (10000)

Only touches internal/seed/mount_store_seed.db (the embedded catalog seed),
never the operational storage/ databases.
"""
import sqlite3

SEED = "/home/z/my-project/mount-store/internal/seed/mount_store_seed.db"

db = sqlite3.connect(SEED)
settings = dict(db.execute("SELECT key, value FROM settings").fetchall())
plan_price = int(settings.get("reseller_plan_price") or 100000)
if plan_price <= 0:
    plan_price = 100000
topup_min = int(settings.get("wallet_topup_min") or 10000)
if topup_min <= 0:
    topup_min = 10000

db.execute(
    "UPDATE products SET selling_price = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND product_type = 'reseller_plan'",
    (plan_price, "reseller-plan-product"),
)
db.execute(
    "UPDATE products SET selling_price = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND product_type = 'wallet_topup'",
    (topup_min, "wallet-topup-product"),
)
db.commit()
print(f"reseller plan price = {plan_price}, wallet topup min = {topup_min}")
for r in db.execute(
    "SELECT id, name, selling_price, product_type FROM products WHERE product_type IN ('reseller_plan','wallet_topup')"
):
    print("  ", r)
zero = db.execute("SELECT COUNT(*) FROM products WHERE COALESCE(selling_price,0)=0").fetchone()[0]
print("products still zero-priced:", zero)
db.close()
