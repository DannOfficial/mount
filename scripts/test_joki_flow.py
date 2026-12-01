#!/usr/bin/env python3
"""End-to-end joki order flow test: guest checkout -> admin confirm payment
-> auto processing (manual-joki, no supplier dispatch) -> admin complete."""
import hashlib, json, re, sqlite3, time, urllib.request, urllib.parse, uuid

BASE = "http://localhost:3000"
DB = "/home/z/my-project/mount-store/storage/mount_store.db"

def req(path, data=None, cookie=None, csrf=None, method=None):
    url = BASE + path
    body = urllib.parse.urlencode(data or {}).encode() if data is not None else None
    r = urllib.request.Request(url, data=body)
    r.add_header("User-Agent", "Mozilla/5.0 (joki-flow-test)")
    if cookie:
        r.add_header("Cookie", cookie)
    if body:
        r.add_header("Content-Type", "application/x-www-form-urlencoded")
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor())
    try:
        resp = opener.open(r, timeout=30)
        return resp.status, resp.read().decode("utf8", "ignore"), dict(resp.headers)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf8", "ignore"), dict(e.headers)

con = sqlite3.connect(DB)
con.row_factory = sqlite3.Row
product = con.execute("SELECT id, name, selling_price FROM products WHERE brand_slug='joki-classic-mobile-legends' AND visible=1 AND status='active' ORDER BY selling_price LIMIT 1").fetchone()
print("joki product:", product["id"], product["name"], product["selling_price"])

idem = uuid.uuid4().hex + "jokiflow"
status, body, _ = req("/checkout", data={
    "product_id": product["id"],
    "idempotency_key": idem,
    "confirm": "1",
    "guest_email": "jokibuyer@example.com",
    "guest_phone": "081234567890",
    "id": "buyer.moonton@example.com",
    "other_id": "Rahasia123",
    "more_id": "Moonton",
    "user_id": "11223344",
    "zone_id": "2147",
})
print("checkout:", status)
order_id = None
if status in (302, 303):
    print("  redirect ok (checkout accepted)")
    row = con.execute("SELECT id, order_number, status, payment_status, customer_data, destination FROM orders WHERE idempotency_key=?", (idem,)).fetchone()
    if row:
        order_id = row["id"]
        print("  order:", row["order_number"], row["status"], row["payment_status"])
        print("  customer_data:", row["customer_data"])
else:
    print("  body head:", body[:400])

con = sqlite3.connect(DB)
con.row_factory = sqlite3.Row
# re-open connection so we see the server's writes
con.close()
con = sqlite3.connect(DB)
con.row_factory = sqlite3.Row
row = con.execute("SELECT id, order_number, status, payment_status, customer_data, destination FROM orders WHERE order_number=?", ("MS-20261127-D3B40FD8",)).fetchone()
if row:
    order_id = row["id"]
    print("order found by number:", row["order_number"], row["status"], row["payment_status"])
    print("  customer_data:", row["customer_data"])
else:
    row = con.execute("SELECT id, order_number, status, payment_status, customer_data, destination FROM orders WHERE idempotency_key=?", (idem,)).fetchone()
    if row:
        order_id = row["id"]
        print("order found by idem:", row["order_number"], row["status"], row["payment_status"])
        print("  customer_data:", row["customer_data"])
assert order_id, "order not created"


# create admin session
admin = con.execute("SELECT id FROM users WHERE role='admin' LIMIT 1").fetchone()
token = uuid.uuid4().hex + uuid.uuid4().hex
csrf = uuid.uuid4().hex
token_hash = hashlib.sha256(token.encode()).hexdigest()
con.execute("INSERT INTO user_sessions (id, user_id, token_hash, csrf_token, expires_at, created_at, user_agent, ip_address) VALUES (?,?,?,?,?,?,?,?)",
            (str(uuid.uuid4()), admin["id"], token_hash, csrf, "2026-12-31 00:00:00", time.strftime("%Y-%m-%d %H:%M:%S"), "test", "127.0.0.1"))
con.commit()
cookie = f"mount_session={token}"
print("admin session created")

# confirm payment via admin endpoint
status, body, _ = req(f"/admin/orders/{order_id}/confirm-payment", data={"_csrf": csrf}, cookie=cookie)
print("confirm-payment:", status)
time.sleep(1)
row = con.execute("SELECT status, payment_status, supplier_status, assigned_supplier FROM orders WHERE id=?", (order_id,)).fetchone()
print("after confirm:", dict(row))

# wait for worker to process order.process job
for i in range(12):
    time.sleep(5)
    row = con.execute("SELECT status, payment_status, supplier_status, assigned_supplier FROM orders WHERE id=?", (order_id,)).fetchone()
    jobs = con.execute("SELECT status, attempts FROM background_jobs WHERE type='order.process' AND payload LIKE ? ORDER BY rowid DESC", (f'%{order_id}%',)).fetchall()
    print(f"  t+{(i+1)*5}s:", dict(row), "| jobs:", [dict(j) for j in jobs])
    if row["status"] == "processing" and row["supplier_status"] == "manual-joki":
        break
    if row["supplier_status"] == "manual-joki":
        break

row = con.execute("SELECT status, supplier_status, assigned_supplier FROM orders WHERE id=?", (order_id,)).fetchone()
print()
print("FINAL order state:", dict(row))
notifs = con.execute("SELECT user_id, kind, title, message FROM notifications WHERE kind='joki_order' ORDER BY rowid DESC LIMIT 2").fetchall()
print("admin notifications:")
for n in notifs:
    print("  ", dict(n))
supplier_logs = con.execute("SELECT action, status FROM supplier_transaction_logs WHERE order_id=?", (order_id,)).fetchall()
print("supplier logs (must be EMPTY - no external dispatch):", [dict(x) for x in supplier_logs])

# admin marks complete
status, body, _ = req(f"/admin/orders/{order_id}/complete", data={"_csrf": csrf}, cookie=cookie)
print("admin complete:", status)
row = con.execute("SELECT status, supplier_status, supplier_reference FROM orders WHERE id=?", (order_id,)).fetchone()
print("after complete:", dict(row))
buyer_notifs = con.execute("SELECT kind, title, message FROM notifications ORDER BY rowid DESC LIMIT 4").fetchall()
print("latest notifications:")
for n in buyer_notifs:
    print("  ", dict(n))
