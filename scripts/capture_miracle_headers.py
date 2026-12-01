#!/usr/bin/env python3
"""Capture real a-api request headers from miraclegaming.store SPA."""
import json, os
from playwright.sync_api import sync_playwright

OUT = "/tmp/miracle_api"
os.makedirs(OUT, exist_ok=True)
captures = []

def on_request(req):
    try:
        if "a-api.miraclegaming.store" not in req.url:
            return
        captures.append({
            "url": req.url,
            "method": req.method,
            "headers": dict(req.headers),
            "post_data": req.post_data,
        })
        print(f"[REQ] {req.method} {req.url[:120]}")
        for k, v in req.headers.items():
            if k.lower() in ("token", "uuid", "authorization", "content-type", "user-agent", "referer", "origin"):
                print(f"      {k}: {v[:60]}")
    except Exception:
        pass

def on_response(resp):
    try:
        if "a-api.miraclegaming.store" not in resp.url:
            return
        if "/v3/user/produk" in resp.url or "/v3/user/kategori" in resp.url:
            body = resp.json()
            fn = resp.url.split("?")[0].replace("/", "_").replace("_a-api_miraclegaming_store", "")[:60] + ".json"
            with open(os.path.join(OUT, "cap_" + fn), "w") as f:
                json.dump({"url": resp.url, "headers": resp.request.headers, "post_data": resp.request.post_data, "data": body}, f, ensure_ascii=False)
            n = len(body.get("data", [])) if isinstance(body.get("data"), list) else 1
            print(f"[CAP {resp.status}] {resp.url[:90]} items={n}")
    except Exception:
        pass

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
        viewport={"width": 412, "height": 915}, is_mobile=True)
    page = ctx.new_page()
    page.on("request", on_request)
    page.on("response", on_response)
    try:
        page.goto("https://miraclegaming.store/", wait_until="networkidle", timeout=45000)
    except Exception as e:
        print("goto err:", e)
    page.wait_for_timeout(4000)
    # navigate to a product page to trigger produk API
    try:
        page.goto("https://miraclegaming.store/id/beli/mobile-legends", wait_until="domcontentloaded", timeout=45000)
        page.wait_for_timeout(5000)
    except Exception as e:
        print("nav err:", e)
    browser.close()

with open(os.path.join(OUT, "request_headers.json"), "w") as f:
    json.dump(captures, f, indent=1)
print(f"\ntotal captured requests: {len(captures)}")
