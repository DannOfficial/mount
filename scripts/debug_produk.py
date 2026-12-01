#!/usr/bin/env python3
"""Debug: navigate one slug and dump the /v3/user/produk response."""
import json, time, sys
from playwright.sync_api import sync_playwright

slug = sys.argv[1] if len(sys.argv) > 1 else "mobile-legends"
resp_holder = {}

def on_response(resp):
    try:
        if "/v3/user/produk" in resp.url:
            body = resp.json()
            slugq = (resp.request.post_data or "").replace("slug=", "").strip()
            resp_holder[slugq] = body
    except Exception as e:
        print("resp err:", e)

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
        viewport={"width": 412, "height": 915}, is_mobile=True)
    page = ctx.new_page()
    page.on("response", on_response)
    page.goto("https://miraclegaming.store/id/beli/mobile-legends", wait_until="domcontentloaded", timeout=45000)
    page.wait_for_timeout(5000)
    found = page.evaluate("""() => {
        const root = document.getElementById('root');
        const fiberKey = Object.keys(root).find(k => k.startsWith('__reactContainer'));
        const container = root[fiberKey];
        const seen = new Set(); const queue = [container];
        while (queue.length) {
            const node = queue.shift();
            if (!node || typeof node !== 'object' || seen.has(node)) continue;
            seen.add(node);
            try {
                const sn = node.stateNode;
                if (sn && typeof sn === 'object' && typeof sn.navigate === 'function') { window.__router = sn; return true; }
            } catch (e) {}
            for (const k of ['child','sibling','return','memoizedState','updateQueue']) {
                try { const v = node[k]; if (v) queue.push(v); } catch(e) {}
            }
        }
        return false;
    }""")
    print("router found:", found)
    print("captured during load:", {k: str(v)[:120] for k, v in resp_holder.items()})
    page.evaluate(f"window.__router.navigate('/id/beli/{slug}')")
    deadline = time.time() + 12
    while time.time() < deadline and slug not in resp_holder:
        page.wait_for_timeout(300)
    if slug in resp_holder:
        body = resp_holder[slug]
        print("keys:", list(body.keys()))
        print(json.dumps(body, ensure_ascii=False)[:1500])
    else:
        print("TIMEOUT for", slug)
        print("current url:", page.url)
    browser.close()
