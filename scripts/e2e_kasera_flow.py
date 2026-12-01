#!/usr/bin/env python3
"""E2E test: checkout -> Kasera invoice (mock) -> payment.paid webhook -> SSE realtime.

Runs against the local dev server on :3003 with the mock Kasera on :9099.
"""
import json
import re
import subprocess
import threading
import time
import uuid

import requests

BASE = "http://127.0.0.1:3003"
MOCK = "http://127.0.0.1:9099"
s = requests.Session()
s.headers["User-Agent"] = "MountE2E/1.0"

failures = []


def check(name, ok, detail=""):
    print(("PASS " if ok else "FAIL ") + name + (f" :: {detail}" if detail and not ok else ""))
    if not ok:
        failures.append(name)


# --- SSE listener for the order topic (started after we know the order id) ---
sse_events = []


def listen_sse(order_id):
    try:
        r = requests.get(f"{BASE}/api/v1/orders/{order_id}/events", stream=True, timeout=30)
        for line in r.iter_lines(decode_unicode=True):
            if line is None:
                continue
            sse_events.append(line)
            if len([e for e in sse_events if e.startswith("data:")]) >= 2:
                return
    except Exception:
        pass


# 1. health + products
r = s.get(BASE + "/healthz", timeout=10)
check("healthz", r.status_code == 200)

r = s.get(BASE + "/api/v1/products?limit=5", timeout=10)
products = r.json().get("data", [])
check("products seeded", len(products) > 0, f"total={r.json().get('total')}")
p = products[0]

# 2. guest checkout
data = {
    "product_id": p["id"],
    "idempotency_key": str(uuid.uuid4()),
    "guest_email": "e2e.mount.test@gmail.com",
    "id": "987654321",
    "confirm": "1",
}
r = s.post(BASE + "/checkout", data=data, timeout=30, allow_redirects=False)
check("checkout 303", r.status_code == 303, f"status={r.status_code} loc={r.headers.get('Location')}")
loc = r.headers.get("Location", "")
check("redirects to payment", "/payment" in loc, loc)
order_id = loc.strip("/").split("/")[1]

# 3. payment page renders with Kasera invoice
r = s.get(BASE + f"/orders/{order_id}/payment", timeout=20)
check("payment page 200", r.status_code == 200)
body = r.text
check("pay now button", "Bayar Sekarang" in body, "invoice URL missing")
check("realtime order id attr", f'data-order-id="{order_id}"' in body, "base.html data-order-id missing")
m = re.search(r"localhost:9099/p/([0-9a-f]+)", body)
check("kasera invoice link present", bool(m), "no mock checkout URL in page")
invoice_id = "payreq_mock_" + m.group(1) if m else ""

# 4. /orders/:id/pay alias works
r = s.get(BASE + f"/orders/{order_id}/pay", timeout=20)
check("/orders/:id/pay 200", r.status_code == 200, f"status={r.status_code}")

# 5. order detail works
r = s.get(BASE + f"/orders/{order_id}", timeout=20)
check("/orders/:id 200", r.status_code == 200)

# 6. start SSE listener, then simulate payment via mock webhook
t = threading.Thread(target=listen_sse, args=(order_id,), daemon=True)
t.start()
time.sleep(1.5)

r = requests.post(f"{MOCK}/__test/pay/{invoice_id}", timeout=15)
check("mock payment webhook", r.status_code == 200, r.text[:120])

# 7. wait for SSE events
t.join(timeout=12)
joined = "\n".join(sse_events)
check("sse connected event", "connected" in joined, joined[:200])
check("sse order update", '"payment_success"' in joined or '"order"' in joined, joined[:300])

# 8. order now paid + processing
r = s.get(BASE + f"/orders/{order_id}", timeout=20)
check("order page still 200", r.status_code == 200)
body = r.text
check("paid badge shown", ("Dibayar" in body) or ("Diproses" in body) or ("Selesai" in body), "no paid status")

# 9. expired-retry flow on a fresh order
data2 = dict(data, idempotency_key=str(uuid.uuid4()))
r = s.post(BASE + "/checkout", data=data2, timeout=30, allow_redirects=False)
order2 = r.headers.get("Location", "").strip("/").split("/")[1]
r = s.get(BASE + f"/orders/{order2}/payment", timeout=20)
m = re.search(r"localhost:9099/p/([0-9a-f]+)", r.text)
check("second order invoice", bool(m))
invoice2 = "payreq_mock_" + m.group(1) if m else ""
r = requests.post(f"{MOCK}/__test/expire/{invoice2}", timeout=15)
check("mock expire webhook", r.status_code == 200, r.text[:120])
# Visiting the payment page after expiry automatically reopens a fresh
# payment window (new invoice, new idempotency key).
r = s.get(BASE + f"/orders/{order2}/payment", timeout=20)
m2 = re.search(r"localhost:9099/p/([0-9a-f]+)", r.text)
new_id = "payreq_mock_" + m2.group(1) if m2 else ""
check("fresh invoice after expiry", bool(m2) and new_id != invoice2, f"old={invoice2} new={new_id}")
# The manual retry POST also works as a fallback.
r = s.post(BASE + f"/orders/{order2}/pay", data={"_csrf": ""}, timeout=20, allow_redirects=False)
check("retry POST redirects", r.status_code in (302, 303), f"status={r.status_code}")

print()
if failures:
    print(f"RESULT: {len(failures)} failure(s): {failures}")
    raise SystemExit(1)
print("RESULT: all checks passed")
