#!/usr/bin/env python3
"""Inspect computed styles of payment icons and img elements on checkout page."""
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
    pg.wait_for_timeout(1000)
    result = pg.evaluate("""() => {
      const out = [];
      const sels = ['.wt-method-row img', '.payment-icons-row img', '.wt-brand-art img',
                    '.wt-method-row', '.product-artwork-image', '.wt-flag-badge img',
                    '.navbar img', 'img[src*="payments"]', '.wt-brand-banner img'];
      const seen = new Set();
      for (const sel of sels) {
        document.querySelectorAll(sel).forEach(el => {
          const cs = getComputedStyle(el);
          const key = sel + '|' + (el.src||'').split('/').pop();
          if (seen.has(key)) return;
          seen.add(key);
          out.push({
            sel: sel, src: (el.src||'').split('/').slice(-2).join('/'),
            bg: cs.backgroundColor, radius: cs.borderRadius,
            w: el.getBoundingClientRect().width, h: el.getBoundingClientRect().height,
            natW: el.naturalWidth, natH: el.naturalHeight
          });
        });
      }
      return out;
    }""")
    for r in result:
        print(f"{r['sel']:26s} src={r['src']:44s} bg={r['bg']:24s} radius={r['radius']:8s} box={r['w']:.0f}x{r['h']:.0f} nat={r['natW']}x{r['natH']}")
    b.close()
