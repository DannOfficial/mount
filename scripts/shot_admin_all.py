#!/usr/bin/env python3
"""Screenshot ALL admin pages on :3003 for UI audit (desktop + mobile)."""
import os
from playwright.sync_api import sync_playwright

OUT = "/tmp/admin_audit"
os.makedirs(OUT, exist_ok=True)
BASE = "http://localhost:3003"

PAGES = [
    ("overview", "/admin"),
    ("orders", "/admin/orders"),
    ("products", "/admin/products"),
    ("product_edit", "/admin/products?edit=first"),
    ("categories", "/admin/categories"),
    ("customers", "/admin/customers"),
    ("payments", "/admin/payments"),
    ("vouchers", "/admin/vouchers"),
    ("banners", "/admin/banners"),
    ("studio", "/admin/banner-studio"),
    ("suppliers", "/admin/suppliers"),
    ("settings", "/admin/settings"),
    ("bot", "/admin/bot"),
    ("wallet", "/admin/wallet"),
    ("logs", "/admin/logs"),
    ("database", "/admin/database"),
    ("emails", "/admin/emails"),
    ("data", "/admin/data"),
]

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, args=["--no-sandbox"])

    # desktop
    ctx = b.new_context(viewport={"width": 1380, "height": 900})
    pg = ctx.new_page()
    pg.goto(BASE + "/login", wait_until="domcontentloaded", timeout=30000)
    pg.fill('input[name="email"]', "admin@local.test")
    pg.fill('input[name="password"]', "LocalTestAdmin123!")
    # submit via JS (button hidden behind turnstile-visibility quirk)
    pg.evaluate("document.querySelector('form').requestSubmit()")
    pg.wait_for_timeout(1500)
    for name, path in PAGES:
        try:
            pg.goto(BASE + path, wait_until="domcontentloaded", timeout=30000)
            pg.wait_for_timeout(900)
            pg.screenshot(path=f"{OUT}/{name}.png", full_page=False)
            print("OK", name)
        except Exception as e:
            print("ERR", name, str(e)[:60])

    # mobile (key pages)
    mob = b.new_context(viewport={"width": 412, "height": 915}, is_mobile=True,
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Mobile Safari/537.36")
    mp = mob.new_page()
    mp.goto(BASE + "/login", wait_until="domcontentloaded", timeout=30000)
    mp.fill('input[name="email"]', "admin@local.test")
    mp.fill('input[name="password"]', "LocalTestAdmin123!")
    mp.evaluate("document.querySelector('form').requestSubmit()")
    mp.wait_for_timeout(1500)
    for name, path in [("m_overview", "/admin"), ("m_orders", "/admin/orders"), ("m_products", "/admin/products"), ("m_settings", "/admin/settings"), ("m_payments", "/admin/payments")]:
        try:
            mp.goto(BASE + path, wait_until="domcontentloaded", timeout=30000)
            mp.wait_for_timeout(900)
            mp.screenshot(path=f"{OUT}/{name}.png", full_page=False)
            print("OK", name)
        except Exception as e:
            print("ERR", name, str(e)[:60])
    b.close()
print("done")
