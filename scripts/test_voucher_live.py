#!/usr/bin/env python3
"""E2E: test voucher apply flow on LIVE site + check console errors."""
from playwright.sync_api import sync_playwright

errors = []
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = b.new_context(viewport={"width": 1280, "height": 900})
    pg = ctx.new_page()
    pg.on("console", lambda m: errors.append(f"[{m.type}] {m.text[:150]}") if m.type in ("error", "warning") else None)
    pg.on("pageerror", lambda e: errors.append(f"[pageerror] {str(e)[:150]}"))

    pg.goto("https://www.mountstore.my.id/products/mobile-legends", wait_until="networkidle", timeout=45000)
    pg.wait_for_timeout(1500)

    # scroll voucher into view, type code, apply
    pg.evaluate("document.getElementById('voucherInput').scrollIntoView({block:'center'})")
    pg.wait_for_timeout(400)
    pg.fill("#voucherInput", "MOUNT")
    pg.click("#voucherApply")
    pg.wait_for_timeout(2500)

    state = pg.evaluate("""() => {
        const fb = document.getElementById('voucherFeedback');
        const inp = document.getElementById('voucherInput');
        return {
            feedbackText: fb ? fb.textContent : 'NO ELEMENT',
            feedbackClass: fb ? fb.className : '',
            feedbackVisible: fb ? fb.getBoundingClientRect().height > 0 && getComputedStyle(fb).display !== 'none' : false,
            inputValue: inp ? inp.value : 'NO ELEMENT',
            total: document.getElementById('sumTotal')?.textContent,
            discountRow: {hidden: document.getElementById('sumDiscountRow')?.hidden, text: document.getElementById('sumDiscount')?.textContent},
        };
    }""")
    for k, v in state.items():
        print(f"{k}: {v}")

    # also test: does checkout.js actually load?
    loaded = pg.evaluate("typeof window.__checkoutLoaded !== 'undefined' ? true : document.querySelectorAll('script[src*=checkout]').length")
    print("checkout scripts on page:", loaded)
    print("console errors:", errors[:6] if errors else "none")
    b.close()
