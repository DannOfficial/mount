#!/usr/bin/env python3
"""Scrape miraclegaming.store: capture all a-api network traffic to JSON files."""
import json, os, sys, time
from playwright.sync_api import sync_playwright

OUT = "/tmp/miracle_api"
os.makedirs(OUT, exist_ok=True)
seen = {}

def on_response(resp):
    try:
        url = resp.url
        if "a-api.miraclegaming.store" not in url:
            return
        key = url.split("?")[0]
        ct = resp.headers.get("content-type", "")
        if "json" not in ct:
            return
        body = resp.json()
        with open(os.path.join(OUT, key.replace("/", "_").replace("_v3_user_", "")[:80] + ".json"), "w") as f:
            json.dump({"url": url, "status": resp.status, "request_headers": {}, "data": body}, f, indent=1)
        seen.setdefault(key, 0)
        seen[key] += 1
        print(f"[CAP] {resp.status} {url[:110]}")
    except Exception as e:
        pass

def run():
    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
        ctx = browser.new_context(
            user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
            viewport={"width": 412, "height": 915},
            is_mobile=True,
        )
        page = ctx.new_page()
        page.on("response", on_response)
        try:
            page.goto("https://miraclegaming.store/", wait_until="networkidle", timeout=45000)
        except Exception as e:
            print("goto err:", e)
        time.sleep(4)
        # scroll to trigger lazy loads
        page.evaluate("window.scrollTo(0, document.body.scrollHeight)")
        time.sleep(3)
        html = page.content()
        with open(os.path.join(OUT, "home_dom.html"), "w") as f:
            f.write(html)
        # save main screenshot
        page.screenshot(path=os.path.join(OUT, "home.png"), full_page=True)
        browser.close()
        print("\n=== captured endpoints ===")
        for k, v in seen.items():
            print(v, k)

if __name__ == "__main__":
    run()
