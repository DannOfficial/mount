#!/usr/bin/env python3
"""Inspect live checkout: voucher visibility + payment page countdown state."""
from playwright.sync_api import sync_playwright

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, args=["--no-sandbox"])

    # Desktop checkout
    ctx = b.new_context(viewport={"width": 1280, "height": 900})
    pg = ctx.new_page()
    pg.goto("https://www.mountstore.my.id/products/mobile-legends", wait_until="networkidle", timeout=45000)
    pg.wait_for_timeout(1500)
    info = pg.evaluate("""() => {
        const v = document.getElementById('voucherInput');
        const fb = document.getElementById('voucherFeedback');
        const out = {};
        if (v) {
            const r = v.getBoundingClientRect();
            const s = getComputedStyle(v);
            out.voucher = {x: Math.round(r.x), y: Math.round(r.y), w: Math.round(r.width), h: Math.round(r.height),
                           display: s.display, visibility: s.visibility, opacity: s.opacity,
                           bg: s.backgroundColor, border: s.border, inViewport: r.top < window.innerHeight && r.bottom > 0};
            const wrap = v.closest('.wt-voucher');
            if (wrap) {
                const ws = getComputedStyle(wrap);
                const wr = wrap.getBoundingClientRect();
                out.wrap = {display: ws.display, h: Math.round(wr.height), y: Math.round(wr.top)};
            }
        } else out.voucher = 'NOT FOUND';
        if (fb) {
            const fs = getComputedStyle(fb);
            out.feedback = {display: fs.display, h: fs.height, text: fb.textContent};
        }
        out.pageHeight = document.body.scrollHeight;
        out.vpHeight = window.innerHeight;
        return out;
    }""")
    for k, v in info.items():
        print(f"{k}: {v}")
    # screenshot the summary step area
    if isinstance(info.get('voucher'), dict):
        pg.evaluate(f"window.scrollTo(0, {max(0, info['voucher']['y'] - 300)})")
        pg.wait_for_timeout(600)
    pg.screenshot(path="/tmp/render/live_checkout_desktop.png")
    print("OK live_checkout_desktop")

    # Mobile checkout
    mob = b.new_context(viewport={"width": 412, "height": 915}, is_mobile=True,
        user_agent="Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Mobile Safari/537.36")
    mp = mob.new_page()
    mp.goto("https://www.mountstore.my.id/products/mobile-legends", wait_until="networkidle", timeout=45000)
    mp.wait_for_timeout(1500)
    minfo = mp.evaluate("""() => {
        const v = document.getElementById('voucherInput');
        if (!v) return {voucher: 'NOT FOUND'};
        const r = v.getBoundingClientRect();
        const s = getComputedStyle(v);
        const wrap = v.closest('.wt-voucher');
        const ws = wrap ? getComputedStyle(wrap) : null;
        return {voucher: {y: Math.round(r.y), w: Math.round(r.width), h: Math.round(r.height),
                          display: s.display, visibility: s.visibility,
                          wrapDisplay: ws ? ws.display : null, wrapH: wrap ? Math.round(wrap.getBoundingClientRect().height) : null}};
    }""")
    print("mobile:", minfo)
    if isinstance(minfo.get('voucher'), dict):
        mp.evaluate(f"window.scrollTo(0, {max(0, minfo['voucher']['y'] - 250)})")
        mp.wait_for_timeout(600)
    mp.screenshot(path="/tmp/render/live_checkout_mobile.png")
    print("OK live_checkout_mobile")

    b.close()
