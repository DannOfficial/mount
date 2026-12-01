#!/usr/bin/env python3
"""Scrape ALL products: goto homepage once, then navigate via history.pushState+popstate."""
import json, os, time, sys
from playwright.sync_api import sync_playwright

OUT = "/tmp/miracle_data"
os.makedirs(OUT, exist_ok=True)
DB_PATH = os.path.join(OUT, "produk_all.json")
produk_db = {}
if os.path.exists(DB_PATH):
    produk_db = json.load(open(DB_PATH))

SLUGS = json.load(open("/tmp/miracle_slugs.json"))
# CLI: optional start index and count
START = int(sys.argv[1]) if len(sys.argv) > 1 else 0
COUNT = int(sys.argv[2]) if len(sys.argv) > 2 else len(SLUGS)
BATCH = SLUGS[START:START + COUNT]

pending = {}

def on_response(resp):
    try:
        if "/v3/user/produk" not in resp.url:
            return
        body = resp.json()
        slug = (resp.request.post_data or "").replace("slug=", "").strip()
        if slug:
            pending[slug] = body
    except Exception:
        pass

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
        viewport={"width": 412, "height": 915}, is_mobile=True)
    page = ctx.new_page()
    page.on("response", on_response)
    page.goto("https://miraclegaming.store/id/beli/mobile-legends", wait_until="domcontentloaded", timeout=45000)
    deadline = time.time() + 15
    while time.time() < deadline and "mobile-legends" not in pending:
        page.wait_for_timeout(300)
    print("warmup captured:", list(pending.keys()))

    done = 0
    for slug in BATCH:
        if slug in produk_db:
            done += 1
            continue
        try:
            page.evaluate(f"""() => {{
                window.history.pushState({{}}, '', '/id/beli/{slug}');
                window.dispatchEvent(new PopStateEvent('popstate', {{state: {{}}}}));
            }}""")
        except Exception as e:
            print("nav err:", e)
            continue
        deadline = time.time() + 12
        while time.time() < deadline and slug not in pending:
            page.wait_for_timeout(250)
        if slug in pending:
            produk_db[slug] = pending[slug]
            try:
                d = pending[slug].get("data", {})
                n = sum(len(g.get("items") or []) for g in (d.get("produk") or []))
            except Exception:
                n = -1
            print(f"[{done+1}/{len(BATCH)}] {slug}: {n}")
        else:
            print(f"[{done+1}/{len(BATCH)}] {slug}: TIMEOUT")
        done += 1
        if done % 20 == 0:
            json.dump(produk_db, open(DB_PATH, "w"))
            print(f"--- saved {len(produk_db)} ---")

    json.dump(produk_db, open(DB_PATH, "w"))
    print(f"DONE: {len(produk_db)} brands saved")
    browser.close()
