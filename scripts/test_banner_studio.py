#!/usr/bin/env python3
"""Test Banner Studio canvas rendering and JS/Python/Rust script engines in browser."""
import base64
from playwright.sync_api import sync_playwright

BASE = "http://localhost:3000"

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
    ctx = browser.new_context(viewport={"width": 1380, "height": 950})
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)

    page.goto(f"{BASE}/login", wait_until="networkidle", timeout=30000)
    page.fill('input[name="email"]', "admin@mountstore.id")
    page.fill('input[name="password"]', "DaniGTPS01")
    page.click('#loginForm button.button-primary')
    page.wait_for_timeout(1200)

    page.goto(f"{BASE}/admin/banner-studio", wait_until="networkidle", timeout=30000)
    page.wait_for_timeout(1500)

    def canvas_stats():
        return page.evaluate("""() => {
            const c = document.getElementById('bannerCanvas');
            const ctx = c.getContext('2d');
            const img = ctx.getImageData(0, 0, c.width, c.height);
            let nonDark = 0, total = 0;
            for (let i = 0; i < img.data.length; i += 40) {
                total++;
                const r = img.data[i], g = img.data[i+1], b = img.data[i+2];
                if (r > 60 || g > 60 || b > 60) nonDark++;
            }
            return {w: c.width, h: c.height, sampleCount: total, nonDark, ratio: (nonDark/total).toFixed(3)};
        }""")

    print("default:", canvas_stats())
    page.screenshot(path="/tmp/render/studio_default.png")

    page.click('.studio-tab[data-tab="script"]')
    page.wait_for_timeout(400)
    for lang in ["js", "python", "rust"]:
        page.select_option('#scriptLang', lang)
        page.wait_for_timeout(300)
        page.click('#scriptRun')
        page.wait_for_timeout(900)
        stats = canvas_stats()
        console_text = page.text_content('#scriptConsole')
        print(f"{lang}: canvas={stats['w']}x{stats['h']} nonDarkRatio={stats['ratio']} console={console_text[:70]}")
        page.screenshot(path=f"/tmp/render/studio_{lang}.png")

    page.click('button[data-w="1080"][data-h="1080"]')
    page.wait_for_timeout(600)
    print("square preset:", canvas_stats())

    page.click('#studioRandomize')
    page.wait_for_timeout(600)
    print("randomize:", canvas_stats())

    png_ok = page.evaluate("""() => {
        const c = document.getElementById('bannerCanvas');
        return c.toDataURL('image/png').slice(0, 30);
    }""")
    print("toDataURL prefix:", png_ok)
    print("page errors:", errors[:5] if errors else "none")
    browser.close()
print("done")
