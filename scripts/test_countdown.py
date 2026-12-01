#!/usr/bin/env python3
"""Verify the payment countdown ticks correctly in a real browser."""
import re
import uuid
import requests
from playwright.sync_api import sync_playwright

BASE = "http://localhost:3003"

# guest checkout
g = requests.Session()
r = g.get(BASE + "/api/v1/products?limit=1", timeout=10)
pid = r.json()["data"][0]["id"]
r = g.post(BASE + "/checkout", data={
    "product_id": pid, "idempotency_key": str(uuid.uuid4()),
    "guest_email": "countdown@gmail.com", "id": "555123444", "confirm": "1",
}, timeout=30, allow_redirects=False)
order_id = r.headers.get("Location", "").strip("/").split("/")[1]
print("order:", order_id)

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, args=["--no-sandbox"])
    pg = b.new_context(viewport={"width": 1280, "height": 900}).new_page()
    pg.goto(BASE + f"/orders/{order_id}/payment", wait_until="domcontentloaded", timeout=30000)
    pg.wait_for_timeout(2500)
    val1 = pg.text_content("#payCountdown")
    pg.wait_for_timeout(2000)
    val2 = pg.text_content("#payCountdown")
    expiry = pg.text_content(".wt-order-row:nth-child(6) dd") if False else pg.evaluate("document.getElementById('payCountdown').dataset.expires")
    print("countdown t0:", val1)
    print("countdown t+2s:", val2)
    print("data-expires:", expiry)
    ok = ("Kedaluwarsa" not in val1) and ("j" in val1 or "m" in val1) and val1 != val2
    print("RESULT:", "PASS — countdown berjalan" if ok else "FAIL — countdown tidak berjalan")
    b.close()
