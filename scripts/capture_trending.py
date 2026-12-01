#!/usr/bin/env python3
"""Capture /v3/user/trending from miraclegaming.store homepage."""
import json, os
from playwright.sync_api import sync_playwright

OUT = "/home/z/my-project/data/miracle_api"
trending = None

def on_response(resp):
    global trending
    try:
        if "/v3/user/trending" in resp.url and trending is None:
            trending = resp.json()
            print("[CAP] trending:", len(trending.get("data", [])))
    except Exception:
        pass

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
        viewport={"width": 412, "height": 915}, is_mobile=True)
    page = ctx.new_page()
    page.on("response", on_response)
    try:
        page.goto("https://miraclegaming.store/", wait_until="networkidle", timeout=45000)
    except Exception as e:
        print("goto err:", e)
    page.wait_for_timeout(4000)
    browser.close()

if trending:
    with open(os.path.join(OUT, "v3_user_trending.json"), "w") as f:
        json.dump(trending, f, ensure_ascii=False)
    print("saved trending slugs:", [t.get("slug") for t in trending.get("data", [])][:10])
else:
    print("trending NOT captured")
