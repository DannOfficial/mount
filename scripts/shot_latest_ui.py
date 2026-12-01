#!/usr/bin/env python3
"""Screenshot latest-code UI (:3003) + live homepage for visual verification."""
import os
from playwright.sync_api import sync_playwright

OUT = "/tmp/render"
os.makedirs(OUT, exist_ok=True)
BASE = "http://localhost:3003"

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])

    # --- public pages (desktop) ---
    ctx = browser.new_context(viewport={"width": 1280, "height": 900})
    page = ctx.new_page()
    for name, path in [("home", "/"), ("products", "/products"), ("payment_methods", "/payment-methods")]:
        try:
            page.goto(BASE + path, wait_until="networkidle", timeout=30000)
            page.wait_for_timeout(1000)
            page.screenshot(path=f"{OUT}/{name}.png")
            print("OK", name)
        except Exception as e:
            print("ERR", name, str(e)[:70])

    # --- admin pages (authenticated) ---
    page.goto(BASE + "/login", wait_until="networkidle")
    page.fill('input[name="email"]', "admin@local.test")
    page.fill('input[name="password"]', "LocalTestAdmin123!")
    page.click('button[type="submit"]')
    page.wait_for_timeout(1500)
    for name, path in [
        ("admin_overview", "/admin"),
        ("admin_orders", "/admin/orders"),
        ("admin_products", "/admin/products"),
        ("admin_settings", "/admin/settings"),
    ]:
        try:
            page.goto(BASE + path, wait_until="networkidle", timeout=30000)
            page.wait_for_timeout(1000)
            page.screenshot(path=f"{OUT}/{name}.png")
            print("OK", name)
        except Exception as e:
            print("ERR", name, str(e)[:70])

    # --- LIVE homepage (real Turnstile) ---
    live = browser.new_context(viewport={"width": 1280, "height": 900})
    lp = live.new_page()
    try:
        lp.goto("https://www.mountstore.my.id/", wait_until="networkidle", timeout=45000)
        lp.wait_for_timeout(2500)
        lp.screenshot(path=f"{OUT}/live_home.png")
        print("OK live_home")
    except Exception as e:
        print("ERR live_home", str(e)[:70])

    # --- mobile home on 3003 ---
    mob = browser.new_context(viewport={"width": 412, "height": 915}, is_mobile=True,
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Mobile Safari/537.36")
    mp = mob.new_page()
    try:
        mp.goto(BASE + "/", wait_until="networkidle", timeout=30000)
        mp.wait_for_timeout(1000)
        mp.screenshot(path=f"{OUT}/home_mobile.png")
        print("OK home_mobile")
    except Exception as e:
        print("ERR home_mobile", str(e)[:70])

    browser.close()
print("done")
