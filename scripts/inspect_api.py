#!/usr/bin/env python3
"""Capture how miraclegaming.store calls its API: inspect request headers/params."""
import json, time
from playwright.sync_api import sync_playwright

captured = []

def on_request(req):
    try:
        url = req.url
        if "a-api.miraclegaming.store" in url:
            captured.append({
                "url": url,
                "method": req.method,
                "headers": dict(req.headers),
                "post_data": req.post_data,
            })
    except Exception:
        pass

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
        viewport={"width": 412, "height": 915}, is_mobile=True)
    page = ctx.new_page()
    page.on("request", on_request)
    try:
        page.goto("https://miraclegaming.store/id/beli/mobile-legends", wait_until="domcontentloaded", timeout=45000)
    except Exception as e:
        print("goto err:", e)
    page.wait_for_timeout(6000)
    # grab localStorage & cookies for uuid clue
    ls = page.evaluate("() => JSON.stringify(localStorage)")
    ss = page.evaluate("() => JSON.stringify(sessionStorage)")
    cookies = ctx.cookies()
    browser.close()

print("=== captured requests ===")
for c in captured[:6]:
    print(json.dumps(c, indent=1)[:1200])
print("\n=== localStorage ===")
print(ls[:800] if ls else None)
print("=== sessionStorage ===")
print(ss[:500] if ss else None)
print("=== cookies ===")
print(json.dumps(cookies, default=str)[:400])
