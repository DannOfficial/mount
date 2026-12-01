#!/usr/bin/env python3
"""Parallel scraper for miraclegaming.store product data.

Each worker thread runs its OWN playwright + chromium instance
(sync_playwright is not thread-safe). Each navigates its slug chunk via
history.pushState + popstate, capturing /v3/user/produk API responses.
Self-limited to ~TIMEOUT_SEC so it can run in foreground tool calls and
resume from /tmp/miracle_data/produk_all.json on the next run.
"""
import json, os, sys, time, threading
from playwright.sync_api import sync_playwright

OUT = "/tmp/miracle_data"
os.makedirs(OUT, exist_ok=True)
DB_PATH = os.path.join(OUT, "produk_all.json")
SLUGS = json.load(open("/tmp/miracle_slugs.json"))
TIMEOUT_SEC = int(sys.argv[1]) if len(sys.argv) > 1 else 520
WORKERS = 4
PER_BRAND_DEADLINE = 5.0

produk_db = {}
if os.path.exists(DB_PATH):
    produk_db = json.load(open(DB_PATH))

remaining = [s for s in SLUGS if s not in produk_db]
print(f"[parallel] total={len(SLUGS)} saved={len(produk_db)} remaining={len(remaining)}", flush=True)

chunks = [remaining[i::WORKERS] for i in range(WORKERS)]
results = {}
results_lock = threading.Lock()
stop_at = time.time() + TIMEOUT_SEC


def save():
    with results_lock:
        tmp = dict(produk_db)
        tmp.update(results)
    json.dump(tmp, open(DB_PATH, "w"), ensure_ascii=False)
    return len(tmp)


def worker(my_slugs, wid):
    if not my_slugs:
        return
    pending = {}
    try:
        with sync_playwright() as p:
            browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
            ctx = browser.new_context(
                user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
                viewport={"width": 412, "height": 915}, is_mobile=True)
            page = ctx.new_page()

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

            page.on("response", on_response)
            warm = my_slugs[0]
            page.goto(f"https://miraclegaming.store/id/beli/{warm}", wait_until="domcontentloaded", timeout=40000)
            deadline = time.time() + 12
            while time.time() < deadline and warm not in pending:
                page.wait_for_timeout(250)
            if warm in pending:
                with results_lock:
                    results[warm] = pending[warm]
            for slug in my_slugs:
                if slug == warm:
                    continue
                if time.time() > stop_at:
                    break
                with results_lock:
                    if slug in results or slug in produk_db:
                        continue
                try:
                    page.evaluate(f"""() => {{
                        window.history.pushState({{}}, '', '/id/beli/{slug}');
                        window.dispatchEvent(new PopStateEvent('popstate', {{state: {{}}}}));
                    }}""")
                except Exception:
                    break
                deadline = time.time() + PER_BRAND_DEADLINE
                while time.time() < deadline and slug not in pending:
                    page.wait_for_timeout(150)
                if slug in pending:
                    with results_lock:
                        results[slug] = pending[slug]
            browser.close()
    except Exception as e:
        print(f"[w{wid}] error: {e}", flush=True)


t0 = time.time()
threads = []
for wid in range(WORKERS):
    th = threading.Thread(target=worker, args=(chunks[wid], wid))
    th.start()
    threads.append(th)
    time.sleep(1.0)
last_save = time.time()
while any(th.is_alive() for th in threads):
    time.sleep(5)
    if time.time() - last_save > 20:
        n = save()
        print(f"[checkpoint] {n} brands", flush=True)
        last_save = time.time()
for th in threads:
    th.join()

n = save()
merged = dict(produk_db)
merged.update(results)
total_items = 0
for body in merged.values():
    try:
        d = body.get("data", {})
        total_items += sum(len(g.get("items") or []) for g in (d.get("produk") or []))
    except Exception:
        pass
print(f"[parallel] captured: {len(results)} | total brands: {n}/{len(SLUGS)} | items: {total_items} | took {time.time()-t0:.0f}s", flush=True)
