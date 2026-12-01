#!/usr/bin/env python3
"""Rebuild catalog caches (miraclegaming.store) after sandbox recycle.

Step 1: load homepage with Playwright, capture kategori + trending JSON.
Step 2: extract all product slugs -> /tmp/miracle_slugs.json
"""
import json, os, time
from playwright.sync_api import sync_playwright

OUT = "/tmp/miracle_api"
os.makedirs(OUT, exist_ok=True)

captured = {}

def on_response(resp):
    try:
        url = resp.url
        if "a-api.miraclegaming.store" not in url:
            return
        if "json" not in resp.headers.get("content-type", ""):
            return
        body = resp.json()
        path = url.split("?")[0].split("a-api.miraclegaming.store")[-1] or "/root"
        key = path.strip("/").replace("/", "_")
        captured[key] = body
        print(f"[CAP] {resp.status} {path}")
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
        page.goto("https://miraclegaming.store/", wait_until="networkidle", timeout=60000)
    except Exception as e:
        print("goto err:", e)
    time.sleep(5)
    page.evaluate("window.scrollTo(0, document.body.scrollHeight)")
    time.sleep(4)
    browser.close()

print("\ncaptured endpoints:", list(captured.keys()))

# Save all
for key, body in captured.items():
    fname = os.path.join(OUT, f"{key[:80]}.json")
    json.dump(body, open(fname, "w"), ensure_ascii=False)
    print("saved", fname)

# Extract slugs from kategori
kategori = captured.get("v3_user_kategori") or captured.get("kategori")
slugs = []
if kategori:
    sections = kategori.get("data") or []
    for sec in sections:
        for k in sec.get("kategori", []):
            slugs.append(k["slug"])
    # dedupe preserving order
    slugs = list(dict.fromkeys(slugs))

if slugs:
    json.dump(slugs, open("/tmp/miracle_slugs.json", "w"))
    print(f"\nSLUGS: {len(slugs)} saved to /tmp/miracle_slugs.json")
    print("sample:", slugs[:8])
else:
    print("\nNO SLUGS captured — kategori response missing")
