#!/usr/bin/env python3
"""E2E test for payment page fixes: countdown, QRIS hidden, voucher full flow.

Runs on :3003 (mock Kasera on :9099). Creates a voucher as admin, checks the
checkout voucher preview, verifies QRIS method is hidden (no qris_v2_string),
and verifies the countdown element receives an ISO target.
"""
import re
import uuid
import requests

BASE = "http://localhost:3003"
s = requests.Session()
s.headers["User-Agent"] = "MountFix/1.0"
failures = []


def check(name, ok, detail=""):
    print(("PASS " if ok else "FAIL ") + name + (f" :: {detail}" if detail and not ok else ""))
    if not ok:
        failures.append(name)


# --- admin login ---
r = s.get(BASE + "/login", timeout=10)
s.post(BASE + "/login", data={"email": "admin@local.test", "password": "LocalTestAdmin123!"}, timeout=10, allow_redirects=False)
r = s.get(BASE + "/admin", timeout=10)
check("admin login", r.status_code == 200)

# ambil CSRF dari form admin
mcsrf = re.search(r'name="_csrf" value="([^"]*)"', r.text)
csrf = mcsrf.group(1) if mcsrf else ""
print(f"csrf token: {'ok' if csrf else 'EMPTY'}")

# --- create a voucher via admin form ---
code = "FIXTEST" + str(uuid.uuid4())[:6].upper()
r = s.post(BASE + "/admin/vouchers", data={
    "code": code, "kind": "fixed", "value": "2000", "max_discount": "0",
    "min_spend": "0", "usage_limit": "0", "per_user_limit": "1",
    "active": "true", "_csrf": csrf,
}, timeout=10, allow_redirects=False)
check("voucher created", r.status_code in (200, 303), f"status={r.status_code}")
r = s.get(BASE + "/admin/vouchers", timeout=10)
check("voucher listed", code in r.text)

# --- product page: QRIS should NOT be in checkout methods (unconfigured) ---
r = s.get(BASE + "/products/mobile-legends", timeout=20)
body = r.text
check("product page 200", r.status_code == 200)
has_qris_radio = re.search(r'name="pay_method_choice" value="gateway:qris"', body)
check("manual QRIS hidden at checkout (no qris_v2_string)", has_qris_radio is None,
      "QRIS radio still present")
# Mode-aware: saat provider=kasera hanya opsi otomatis; saat manual, metode lain tampil.
has_auto = "Pembayaran Otomatis" in body
has_other = 'value="gateway:' in body
check("payment options offered (auto or manual)", has_auto or has_other,
      "no payment options rendered")

# --- voucher preview endpoint with the real voucher ---
r = s.get(BASE + "/api/v1/products?limit=1", timeout=10)
prod_id = r.json()["data"][0]["id"]
r = s.post(BASE + "/api/v1/voucher/preview", data={"code": code, "product_id": prod_id, "_csrf": csrf}, timeout=10)
try:
    d = r.json()
except Exception:
    d = {}
check("voucher preview valid", d.get("valid") is True and d.get("discount") == 2000, str(d)[:120])

# --- guest checkout to payment page: countdown uses ISO target ---
g = requests.Session()  # sesi tamu terpisah (tanpa CSRF admin)
data = {
    "product_id": prod_id, "idempotency_key": str(uuid.uuid4()),
    "guest_email": "fix.test@gmail.com", "id": "123456789", "confirm": "1",
}
r = g.post(BASE + "/checkout", data=data, timeout=30, allow_redirects=False)
loc = r.headers.get("Location", "")
check("checkout redirect", "/payment" in loc, loc)
order_id = loc.strip("/").split("/")[1]

r = s.get(BASE + f"/orders/{order_id}/payment", timeout=20)
body = r.text
m = re.search(r'data-expires="([^"]+)"', body)
check("countdown target present", m is not None)
if m:
    iso = m.group(1)
    check("countdown target is ISO (YYYY-MM-DDTHH:MM)", re.match(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}", iso) is not None, iso)
check("no QRIS-unconfigured warning on payment page", "QRIS belum dikonfigurasi" not in body)
check("kasera invoice link present", "localhost:9099/p/" in body)

print()
if failures:
    print(f"RESULT: {len(failures)} failure(s): {failures}")
    raise SystemExit(1)
print("RESULT: all checks passed")
