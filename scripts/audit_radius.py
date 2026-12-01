#!/usr/bin/env python3
"""Audit border-radius and white backgrounds of key visual elements."""
import sqlite3
from playwright.sync_api import sync_playwright

con = sqlite3.connect("/home/z/my-project/mount-store/storage/mount_store.db")
cur = con.cursor()
cur.execute("SELECT slug FROM products WHERE deleted_at IS NULL LIMIT 1")
slug = cur.fetchone()[0]
con.close()

with sync_playwright() as p:
    b = p.chromium.launch()
    pg = b.new_page(viewport={"width": 1440, "height": 1000})
    pg.goto(f"http://localhost:3000/products/{slug}", wait_until="networkidle", timeout=30000)
    pg.wait_for_timeout(800)
    result = pg.evaluate("""() => {
      const out = [];
      const sels = ['.wt-brand-art', '.wt-brand-banner', '.wt-brand-banner img', '.wt-method-row',
                    '.wt-step', '.wt-denom', '.wt-collapse', '.wt-input', '.wt-btn',
                    '.product-visual', '.wt-brand-card', '.wt-brand-card .wt-brand-art',
                    '.wt-qr-panel img.qris-image', '.wt-nickname', '.wt-voucher'];
      for (const sel of sels) {
        document.querySelectorAll(sel).forEach((el, i) => {
          if (i > 1) return;
          const cs = getComputedStyle(el);
          out.push({sel, radius: cs.borderRadius, bg: cs.backgroundColor,
                    w: Math.round(el.getBoundingClientRect().width), h: Math.round(el.getBoundingClientRect().height)});
        });
      }
      return out;
    }""")
    for r in result:
        print(f"{r['sel']:28s} {r['w']}x{r['h']:4d}  radius={r['radius']:10s} bg={r['bg']}")
    b.close()
