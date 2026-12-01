#!/usr/bin/env python3
"""Screenshot admin pages (desktop + mobile) with authenticated session."""
import os
from playwright.sync_api import sync_playwright

OUT = "/tmp/render"
os.makedirs(OUT, exist_ok=True)
BASE = "http://localhost:3000"

ADMIN_PAGES = [
    ("admin_overview", "/admin"),
    ("admin_products", "/admin/products"),
    ("admin_settings", "/admin/settings"),
    ("admin_customers", "/admin/customers"),
    ("admin_customer_detail", None),
    ("admin_bot", "/admin/bot"),
    ("admin_payments", "/admin/payments"),
    ("admin_banners", "/admin/banners"),
    ("admin_studio", "/admin/banner-studio"),
    ("admin_orders", "/admin/orders"),
    ("admin_categories", "/admin/categories"),
    ("admin_suppliers", "/admin/suppliers"),
    ("admin_vouchers", "/admin/vouchers"),
    ("admin_wallet", "/admin/wallet"),
    ("admin_logs", "/admin/logs"),
]

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(viewport={"width": 1380, "height": 900})
    page = ctx.new_page()
    page.goto(f"{BASE}/login", wait_until="networkidle", timeout=30000)
    page.fill('input[name="email"]', "admin@mountstore.id")
    page.fill('input[name="password"]', "DaniGTPS01")
    page.click('#loginForm button.button-primary')
    page.wait_for_timeout(1500)

    customer_id = None
    for name, path in ADMIN_PAGES:
        try:
            if name == "admin_customer_detail":
                page.goto(f"{BASE}/admin/customers", wait_until="networkidle", timeout=30000)
                link = page.query_selector('table tbody tr a[href^="/admin/customers/"]')
                if not link:
                    print(f"SKIP {name}: no customer link")
                    continue
                href = link.get_attribute("href")
                page.goto(BASE + href, wait_until="networkidle", timeout=30000)
            else:
                page.goto(BASE + path, wait_until="networkidle", timeout=30000)
            page.wait_for_timeout(900)
            page.screenshot(path=f"{OUT}/{name}_desktop.png", full_page=False)
            print(f"OK {name} desktop")
        except Exception as e:
            print(f"ERR {name} desktop: {str(e)[:90]}")

    mob = browser.new_context(
        viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True,
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36")
    mp = mob.new_page()
    mp.goto(f"{BASE}/login", wait_until="networkidle", timeout=30000)
    mp.fill('input[name="email"]', "admin@mountstore.id")
    mp.fill('input[name="password"]', "DaniGTPS01")
    mp.click("#loginForm button.button-primary")
    mp.wait_for_timeout(1500)

    for name, path in ADMIN_PAGES:
        try:
            if name == "admin_customer_detail":
                mp.goto(f"{BASE}/admin/customers", wait_until="networkidle", timeout=30000)
                link = mp.query_selector('table tbody tr a[href^="/admin/customers/"]')
                if not link:
                    continue
                mp.goto(BASE + link.get_attribute("href"), wait_until="networkidle", timeout=30000)
            else:
                mp.goto(BASE + path, wait_until="networkidle", timeout=30000)
            mp.wait_for_timeout(900)
            mp.screenshot(path=f"{OUT}/{name}_mobile.png", full_page=False)
            print(f"OK {name} mobile")
        except Exception as e:
            print(f"ERR {name} mobile: {str(e)[:90]}")

    try:
        mp.goto(f"{BASE}/admin/banner-studio", wait_until="networkidle", timeout=30000)
        mp.wait_for_timeout(1500)
        mp.screenshot(path=f"{OUT}/admin_studio_mobile_full.png", full_page=True)
        print("OK studio mobile full")
        page.goto(f"{BASE}/admin/banner-studio", wait_until="networkidle", timeout=30000)
        page.wait_for_timeout(1500)
        page.screenshot(path=f"{OUT}/admin_studio_desktop_full.png", full_page=True)
        print("OK studio desktop full")
    except Exception as e:
        print(f"ERR studio full: {str(e)[:90]}")
    browser.close()
print("done")
