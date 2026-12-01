#!/usr/bin/env bash
set -u
BASE="http://127.0.0.1:3901"
JAR=/tmp/e2e/cookies.txt
rm -f "$JAR"

extract_csrf() {
  rg -o 'name="_csrf" value="[^"]+"' "$1" | head -1 | sed 's/.*value="//;s/"$//'
}

echo "== 1. login admin =="
curl -fsS -c "$JAR" "$BASE/login" -o /tmp/e2e/login.html
CSRF=$(extract_csrf /tmp/e2e/login.html)
curl -fsS -b "$JAR" -c "$JAR" -X POST "$BASE/login" \
  -d "email=admin@test.id&password=TestAdmin123!&_csrf=$CSRF" \
  -o /dev/null -w "login: %{http_code} %{redirect_url}\n"

echo "== 2. save QRIS string + method =="
QRIS_STR="00020101021126670014ID.CO.QRIS.WWW0118936000117090000000202Uw10230311A1B2C3D4E5F602150511505911505115051159000020303UKE5204581253033605802ID5911MOUNT STORE6007JAKARTA6105103216304A1B2"
curl -fsS -b "$JAR" -c "$JAR" "$BASE/admin/payments" -o /tmp/e2e/admpay.html
ACSRF=$(extract_csrf /tmp/e2e/admpay.html)
curl -fsS -b "$JAR" -c "$JAR" -X POST "$BASE/admin/payments" \
  --data-urlencode "_csrf=$ACSRF" \
  --data-urlencode "code=qris" \
  --data-urlencode "name=QRIS - Semua Aplikasi Bank/E-Wallet" \
  --data-urlencode "type=qris" \
  --data-urlencode "logo=/static/images/payments/qris.svg" \
  --data-urlencode "fee_percent=0" \
  --data-urlencode "sort_order=1" \
  --data-urlencode "active=on" \
  --data-urlencode "qris_v2_string=$QRIS_STR" \
  -o /dev/null -w "qris save: %{http_code} %{redirect_url}\n"

echo "== 3. seed test product =="
python3 - <<'PYEOF'
import sqlite3, json
con = sqlite3.connect("/tmp/e2e/storage/mount_store.db")
con.execute("PRAGMA journal_mode=WAL")
fields = json.dumps([{"name":"user_id","label":"User ID / ID pemain","required":True}])
con.execute("""INSERT OR REPLACE INTO products
 (id, code, name, slug, category_id, description, required_fields, selling_price,
  capital_price, status, visible, stock, unlimited_stock, product_type, brand,
  brand_slug, group_name, created_at, updated_at)
 VALUES (?,?,?,?,?,?,?,?,?, 'active', 1, 1, 1, 'topup', 'E2E Game',
  'e2e-game', 'Top Up', datetime('now'), datetime('now'))""",
 ("e2e-product-1", "E2E1", "E2E 100 Diamond", "e2e-100-diamond", "cat-e2e",
  "Produk uji E2E", fields, 50000, 40000))
con.execute("""INSERT OR IGNORE INTO categories (id, name, slug, icon, sort_order, active, created_at, updated_at)
 VALUES ('cat-e2e','E2E Game','e2e-game','game',1,1,datetime('now'),datetime('now'))""")
con.commit()
con.close()
print("product inserted")
PYEOF

echo "== 4. guest checkout with QRIS =="
curl -fsS -c "$JAR" -b "$JAR" "$BASE/products/e2e-game" -o /tmp/e2e/checkout.html -w "checkout-page=%{http_code}\n"
CCSRF=$(extract_csrf /tmp/e2e/checkout.html)
IDEM=$(rg -o 'name="idempotency_key" value="[^"]+"' /tmp/e2e/checkout.html | head -1 | sed 's/.*value="//;s/"$//')
echo "csrf=$CCSRF idem=$IDEM"
curl -fsS -b "$JAR" -c "$JAR" -X POST "$BASE/checkout" \
  --data-urlencode "product_id=e2e-product-1" \
  --data-urlencode "user_id=123456789" \
  --data-urlencode "guest_email=guest@test.id" \
  --data-urlencode "guest_phone=081234567890" \
  --data-urlencode "confirm=on" \
  --data-urlencode "payment_method=qris" \
  --data-urlencode "idempotency_key=$IDEM" \
  --data-urlencode "voucher_code=" \
  --data-urlencode "_csrf=$CCSRF" \
  -o /dev/null -w "checkout: %{http_code} %{redirect_url}\n"
CHECKOUT_OUT=$(curl -fsS -b "$JAR" -c "$JAR" -X POST "$BASE/checkout" \
  --data-urlencode "product_id=e2e-product-1" \
  --data-urlencode "user_id=123456789" \
  --data-urlencode "guest_email=guest2@test.id" \
  --data-urlencode "guest_phone=081234567891" \
  --data-urlencode "confirm=on" \
  --data-urlencode "payment_method=qris" \
  --data-urlencode "idempotency_key=$IDEM-2" \
  --data-urlencode "voucher_code=" \
  --data-urlencode "_csrf=$CCSRF" \
  -o /dev/null -w "%{http_code} %{redirect_url}")
echo "checkout2: $CHECKOUT_OUT"
ORDER_URL=$(echo "$CHECKOUT_OUT" | awk '{print $2}' | sed 's/\?.*//')
ORDER_ID=$(echo "$ORDER_URL" | sed 's|.*/orders/||;s|/payment||')
echo "order_id=$ORDER_ID"

echo "== 5. payment page + QR =="
curl -fsS -b "$JAR" -o /tmp/e2e/paypage.html -w "paypage=%{http_code}\n" "$BASE$ORDER_URL"
curl -fsS -b "$JAR" -o /tmp/e2e/qr.png -w "qr.png=%{http_code} type=%{content_type} size=%{size_download}\n" "$BASE/orders/$ORDER_ID/qr.png"
python3 - <<PYEOF
import re, sqlite3
html = open('/tmp/e2e/paypage.html').read()
amount = re.search(r'wt-qr-amount">([^<]+)<', html)
merchant = re.search(r'wt-qr-merchant">([^<]+)<', html)
print('amount shown:', amount.group(1) if amount else 'NOT FOUND')
print('merchant shown:', merchant.group(1) if merchant else 'NOT FOUND')
con = sqlite3.connect('/tmp/e2e/storage/mount_store.db')
row = con.execute('SELECT amount, provider, status, qr_string != "", channel_name FROM payments WHERE order_id=?', ('$ORDER_ID',)).fetchone()
print('payment row: amount=%s provider=%s status=%s has_qr=%s channel=%s' % row)
PYEOF
python3 -c "
from PIL import Image
img = Image.open('/tmp/e2e/qr.png')
print('QR image:', img.size, img.mode)
"

echo "== 6. signed webhook =="
AMOUNT=$(python3 -c "
import sqlite3
con = sqlite3.connect('/tmp/e2e/storage/mount_store.db')
print(con.execute('SELECT amount FROM payments WHERE order_id=?', ('$ORDER_ID',)).fetchone()[0])
")
echo "expected amount: $AMOUNT"
BODY="{\"event\":\"payment.paid\",\"amount\":$AMOUNT,\"reference\":\"e2e-trx-001\",\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}"
SIG=$(python3 -c "
import hmac, hashlib
secret = b'test-secret-32-characters-minimum-ok!'
body = '''$BODY'''.encode()
print(hmac.new(secret, body, hashlib.sha256).hexdigest())
")
curl -fsS -X POST "$BASE/webhooks/qris" -H "Content-Type: application/json" -H "X-QRIS-Signature: sha256=$SIG" -d "$BODY" -w "webhook=%{http_code}\n"

echo "== 7. verify paid + processed =="
sleep 3
python3 - <<PYEOF
import sqlite3
con = sqlite3.connect('/tmp/e2e/storage/mount_store.db')
pay = con.execute('SELECT status, paid_at IS NOT NULL, provider_ref FROM payments WHERE order_id=?', ('$ORDER_ID',)).fetchone()
order = con.execute('SELECT status, payment_status FROM orders WHERE id=?', ('$ORDER_ID',)).fetchone()
we = con.execute("SELECT provider, event_id, status FROM webhook_events WHERE provider='qris' ORDER BY received_at DESC LIMIT 1").fetchone()
print('payment:', pay)
print('order:', order)
print('webhook_event:', we)
PYEOF
curl -fsS -b "$JAR" -o /tmp/e2e/paypage2.html -w "paypage-after=%{http_code}\n" "$BASE$ORDER_URL"
rg -c "Pembayaran sudah diverifikasi|Lihat Detail Pesanan" /tmp/e2e/paypage2.html || echo "NOT-PAID-UI"

echo "== 8. replay (idempotent) + bad sig =="
curl -fsS -X POST "$BASE/webhooks/qris" -H "Content-Type: application/json" -H "X-QRIS-Signature: sha256=$SIG" -d "$BODY" -w "webhook-replay=%{http_code}\n"
curl -sS -X POST "$BASE/webhooks/qris" -H "Content-Type: application/json" -H "X-QRIS-Signature: sha256=deadbeef" -d "$BODY" -o /dev/null -w "webhook-badsig=%{http_code}\n"
