#!/usr/bin/env python3
"""Finish joki flow test: verify admin notification recipient + mark complete."""
import hashlib, json, sqlite3, time, urllib.request, urllib.parse, uuid

BASE = "http://localhost:3000"
DB = "/home/z/my-project/mount-store/storage/mount_store.db"

def req(path, data=None, cookie=None):
    url = BASE + path
    body = urllib.parse.urlencode(data or {}).encode() if data is not None else None
    r = urllib.request.Request(url, data=body)
    r.add_header("User-Agent", "Mozilla/5.0 (joki-flow-test)")
    if cookie:
        r.add_header("Cookie", cookie)
    if body:
        r.add_header("Content-Type", "application/x-www-form-urlencoded")
    try:
        resp = urllib.request.build_opener().open(r, timeout=30)
        return resp.status, resp.read().decode("utf8", "ignore")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf8", "ignore")

con = sqlite3.connect(DB)
con.row_factory = sqlite3.Row
admin = con.execute("SELECT id, email, role FROM users WHERE role='admin' LIMIT 1").fetchone()
print("admin:", admin["email"])
n = con.execute("SELECT user_id, title, message FROM notifications WHERE type='joki_order' ORDER BY rowid DESC LIMIT 1").fetchone()
print("joki notification recipient:", n["user_id"], "== admin?", n["user_id"] == admin["id"])

order = con.execute("SELECT id, order_number, status FROM orders WHERE order_number='MS-20261127-D3B40FD8'").fetchone()
print("order:", order["order_number"], order["status"])

# fresh admin session
token = uuid.uuid4().hex + uuid.uuid4().hex
csrf = uuid.uuid4().hex
token_hash = hashlib.sha256(token.encode()).hexdigest()
con.execute("INSERT INTO user_sessions (id, user_id, token_hash, csrf_token, expires_at, created_at, user_agent, ip_address) VALUES (?,?,?,?,?,?,?,?)",
            (str(uuid.uuid4()), admin["id"], token_hash, csrf, "2026-12-31 00:00:00", time.strftime("%Y-%m-%d %H:%M:%S"), "test", "127.0.0.1"))
con.commit()
cookie = f"mount_session={token}"

status, body = req(f"/admin/orders/{order['id']}/complete", data={"_csrf": csrf}, cookie=cookie)
print("admin complete POST:", status)
row = con.execute("SELECT status, supplier_status, supplier_reference FROM orders WHERE id=?", (order["id"],)).fetchone()
print("after complete:", dict(row))

# verify admin orders joki filter page renders
status, body = req("/admin/orders?joki=1", cookie=cookie)
print("admin orders joki filter:", status, "| contains order:", order["order_number"] in body)

# verify admin order detail renders the joki panel
status, body = req(f"/admin/orders/{order['id']}", cookie=cookie)
print("admin order detail:", status, "| joki panel:", "Pesanan Joki Akun" in body,
      "| data table:", "Data Akun" in body and "Rahasia123" in body,
      "| complete button:", ("Tandai Joki Selesai" in body) if row["status"] != "completed" else "(already completed)")
