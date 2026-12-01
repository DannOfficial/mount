#!/usr/bin/env python3
"""Screenshot checkout page to inspect white backgrounds / square corners."""
import sys
from playwright.sync_api import sync_playwright

BASE = "http://localhost:3000"
slug = sys.argv[1] if len(sys.argv) > 1 else None
out = sys.argv[2] if len(sys.argv) > 2 else "/tmp/render/checkout.png"

if not slug:
    import sqlite3
    con = sqlite3.connect("/home/z/my-project/mount-store/storage/mount_store.db")
    cur = con.cursor()
    cur.execute("SELECT slug FROM products WHERE deleted_at IS NULL LIMIT 1")
    row = cur.fetchone()
    con.close()
    slug = row[0] if row else None

if not slug:
    print("no product found")
    sys.exit(1)

print("slug:", slug)
with sync_playwright() as p:
    b = p.chromium.launch()
    pg = b.new_page(viewport={"width": 1440, "height": 1000})
    pg.goto(f"{BASE}/products/{slug}", wait_until="networkidle", timeout=30000)
    pg.wait_for_timeout(1500)
    pg.screenshot(path=out, full_page=True)
    print("saved:", out, "url:", pg.url)
    b.close()
