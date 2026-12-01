#!/usr/bin/env python3
"""Screenshot key pages of MOUNT STORE for visual verification."""
import sys
from playwright.sync_api import sync_playwright

pages = [
    ("home", "http://localhost:3000/", None),
    ("products", "http://localhost:3000/products", None),
    ("mlbb_checkout", "http://localhost:3000/products/mobile-legends", None),
    ("payment_methods", "http://localhost:3000/payment-methods", None),
    ("login", "http://localhost:3000/login", None),
]

out_dir = "/tmp/render"
import os
os.makedirs(out_dir, exist_ok=True)

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(viewport={"width": 1280, "height": 900}, is_mobile=False)
    page = ctx.new_page()
    for name, url, _ in pages:
        try:
            page.goto(url, wait_until="networkidle", timeout=30000)
            page.wait_for_timeout(1200)
            page.screenshot(path=f"{out_dir}/{name}.png", full_page=False)
            print(f"OK {name}")
        except Exception as e:
            print(f"ERR {name}: {str(e)[:80]}")
    # mobile view of home
    mob = browser.new_context(viewport={"width": 412, "height": 915}, is_mobile=True,
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36")
    mp = mob.new_page()
    try:
        mp.goto("http://localhost:3000/", wait_until="networkidle", timeout=30000)
        mp.wait_for_timeout(1200)
        mp.screenshot(path=f"{out_dir}/home_mobile.png", full_page=False)
        print("OK home_mobile")
    except Exception as e:
        print(f"ERR home_mobile: {str(e)[:80]}")
    browser.close()
print("done")
