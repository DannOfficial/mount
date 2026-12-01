#!/usr/bin/env python3
"""Debug why login submit button is invisible on :3003."""
from playwright.sync_api import sync_playwright

BASE = "http://localhost:3003"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, args=["--no-sandbox"])
    pg = b.new_context(viewport={"width": 1280, "height": 900}).new_page()
    pg.goto(BASE + "/login", wait_until="networkidle", timeout=30000)
    pg.wait_for_timeout(1200)
    info = pg.evaluate("""() => {
        const btn = document.querySelector('button[type="submit"]');
        if (!btn) return {found: false};
        const r = btn.getBoundingClientRect();
        const style = getComputedStyle(btn);
        const pinModal = document.getElementById('pinLoginModal');
        const pr = pinModal ? pinModal.getBoundingClientRect() : null;
        const ps = pinModal ? getComputedStyle(pinModal) : null;
        const center = document.elementFromPoint(640, 450);
        return {
            found: true,
            rect: {x: r.x, y: r.y, w: r.width, h: r.height},
            display: style.display, visibility: style.visibility, opacity: style.opacity,
            pinModal: ps ? {display: ps.display, visibility: ps.visibility, hiddenAttr: pinModal.hidden} : null,
            centerElement: center ? center.tagName + '.' + (center.className || '') : null,
            bodyChildren: document.body.children.length,
            overlays: [...document.querySelectorAll('.modal-backdrop')].map(m =>
                ({id: m.id, display: getComputedStyle(m).display, hidden: m.hidden}))
        };
    }""")
    for k, v in info.items():
        print(f"{k}: {v}")
    pg.screenshot(path="/tmp/render/login_debug.png")
    b.close()
