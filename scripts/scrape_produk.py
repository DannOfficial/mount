#!/usr/bin/env python3
"""Scrape ALL product data from miraclegaming.store via React Router SPA navigation."""
import json, os, time, sys
from playwright.sync_api import sync_playwright

OUT = "/tmp/miracle_data"
os.makedirs(OUT, exist_ok=True)
DB_PATH = os.path.join(OUT, "produk_all.json")
produk_db = {}
if os.path.exists(DB_PATH):
    produk_db = json.load(open(DB_PATH))

SLUGS = json.load(open("/tmp/miracle_slugs.json"))
BATCH_START = int(sys.argv[1]) if len(sys.argv) > 1 else 0
BATCH_END = int(sys.argv[2]) if len(sys.argv) > 2 else len(SLUGS)
BATCH = SLUGS[BATCH_START:BATCH_END]

pending = {}
def on_response(resp):
    try:
        if "a-api.miraclegaming.store/v3/user/produk" not in resp.url:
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
    page.wait_for_timeout(4500)

    # Find React Router
    router = page.evaluate("""() => {
        const root = document.getElementById('root');
        const fiberKey = Object.keys(root).find(k => k.startsWith('__reactContainer'));
        const container = root[fiberKey];
        const seen = new Set();
        const queue = [container];
        while (queue.length) {
            const node = queue.shift();
            if (!node || typeof node !== 'object' || seen.has(node)) continue;
            seen.add(node);
            try {
                const sn = node.stateNode;
                if (sn && typeof sn === 'object' && typeof sn.navigate === 'function' && typeof sn.state !== 'undefined') {
                    window.__router = sn; return true;
                }
            } catch (e) {}
            for (const k of ['child','sibling','return','memoizedState','updateQueue']) {
                try { const v = node[k]; if (v) queue.push(v); } catch(e) {}
            }
            try {
                const props = node.memoizedProps || node.pendingProps;
                if (props && typeof props === 'object' && !seen.has(props)) {
                    for (const pk of Object.keys(props)) {
                        const pv = props[pk];
                        if (pv && typeof pv === 'object' && !seen.has(pv)) {
                            if (typeof pv.navigate === 'function') { window.__router = pv; return true; }
                            queue.push(pv);
                        }
                    }
                }
            } catch(e) {}
        }
        return false;
    }""")
    if not router:
        print("FAILED to find router")
        sys.exit(1)

    done = 0
    for slug in BATCH:
        if slug in produk_db:
            done += 1
            continue
        pending.clear()
        try:
            page.evaluate(f"window.__router.navigate('/id/beli/{slug}')")
        except Exception as e:
            print("nav err:", e)
            continue
        # wait for response with timeout
        deadline = time.time() + 14
        while time.time() < deadline and slug not in pending:
            page.wait_for_timeout(300)
        if slug in pending:
            produk_db[slug] = pending[slug]
            n_items = 0
            try:
                data = pending[slug].get("data", {}).get("data", {})
                for grp in (data.get("produk") or []):
                    n_items += len(grp.get("items", []))
            except Exception:
                pass
            print(f"[{done+1}/{len(BATCH)}] {slug}: {n_items} items")
        else:
            print(f"[{done+1}/{len(BATCH)}] {slug}: TIMEOUT")
        done += 1
        if done % 25 == 0:
            json.dump(produk_db, open(DB_PATH, "w"))
            print(f"--- saved {len(produk_db)} ---")

    json.dump(produk_db, open(DB_PATH, "w"))
    print(f"DONE: {len(produk_db)} brands saved")
    browser.close()
