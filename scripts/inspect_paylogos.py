#!/usr/bin/env python3
"""Element-level screenshot + pixel analysis of payment logos."""
import sqlite3
from playwright.sync_api import sync_playwright
from PIL import Image
import io

con = sqlite3.connect("/home/z/my-project/mount-store/storage/mount_store.db")
cur = con.cursor()
cur.execute("SELECT slug FROM products WHERE deleted_at IS NULL LIMIT 1")
slug = cur.fetchone()[0]
con.close()

with sync_playwright() as p:
    b = p.chromium.launch()
    pg = b.new_page(viewport={"width": 1440, "height": 1400})
    pg.goto(f"http://localhost:3000/products/{slug}", wait_until="networkidle", timeout=30000)
    pg.wait_for_timeout(800)
    # computed bg of method imgs
    info = pg.evaluate("""() => {
      return [...document.querySelectorAll('.wt-method-row img')].map(el => {
        const cs = getComputedStyle(el);
        const r = el.getBoundingClientRect();
        return {src: el.src.split('/').pop(), bg: cs.backgroundColor, radius: cs.borderRadius,
                x: r.x, y: r.y, w: r.width, h: r.height};
      });
    }""")
    for i in info:
        print(f"{i['src']:18s} bg={i['bg']:24s} radius={i['radius']:8s} at ({i['x']:.0f},{i['y']:.0f}) {i['w']:.0f}x{i['h']:.0f}")
    # screenshot the whole pay section
    sec = pg.locator(".wt-step", has=pg.locator(".wt-method-row")).last
    sec.screenshot(path="/tmp/render/pay_section.png")
    b.close()

# pixel analysis: check background right at the logo tile edges (inside padding area)
im = Image.open("/tmp/render/pay_section.png").convert("RGB")
print("\npay_section size:", im.size)
for i in info:
    # tile coords relative to section: need offset; just check overall whites
    pass
# count pure white pixels in section
w, h = im.size
whites = sum(1 for y in range(0, h, 3) for x in range(0, w, 3)
             if im.getpixel((x, y)) >= (240, 240, 240))
total = (w // 3) * (h // 3)
print(f"white-ish pixels in payment section: {whites}/{total} ({100*whites/total:.1f}%)")
