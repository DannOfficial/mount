-- 0009: Guest checkout — orders.user_id tidak lagi FK ke users sehingga pesanan
-- tanpa akun (user_id='') dapat dibuat. Rebuild orders (SQLite tidak bisa ALTER FK),
-- dengan backup/restore payments & refunds agar baris tidak ter-cascade saat DROP.

CREATE TABLE sqlv_payments_backup AS SELECT * FROM payments;
CREATE TABLE sqlv_refunds_backup AS SELECT * FROM refunds;

DROP TABLE payments;
DROP TABLE refunds;

CREATE TABLE sqlv_orders_new (
  id TEXT PRIMARY KEY,
  order_number TEXT NOT NULL UNIQUE,
  user_id TEXT NOT NULL DEFAULT '',
  product_id TEXT NOT NULL REFERENCES products(id),
  quantity INTEGER NOT NULL DEFAULT 1,
  unit_price INTEGER NOT NULL,
  total INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending_payment',
  payment_status TEXT NOT NULL DEFAULT 'pending',
  customer_data TEXT NOT NULL DEFAULT '{}',
  destination TEXT NOT NULL DEFAULT '',
  assigned_supplier TEXT REFERENCES suppliers(id),
  supplier_reference TEXT NOT NULL DEFAULT '',
  supplier_status TEXT NOT NULL DEFAULT '',
  failure_reason TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT NOT NULL UNIQUE,
  expires_at DATETIME,
  paid_at DATETIME,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  version INTEGER NOT NULL DEFAULT 0,
  supplier_attempt_id TEXT NOT NULL DEFAULT '',
  supplier_transaction_id TEXT NOT NULL DEFAULT '',
  next_status_check_at DATETIME
);

INSERT INTO sqlv_orders_new (id, order_number, user_id, product_id, quantity, unit_price, total, status, payment_status, customer_data, destination, assigned_supplier, supplier_reference, supplier_status, failure_reason, idempotency_key, expires_at, paid_at, created_at, updated_at, version, supplier_attempt_id, supplier_transaction_id, next_status_check_at)
SELECT id, order_number, user_id, product_id, quantity, unit_price, total, status, payment_status, customer_data, destination, assigned_supplier, supplier_reference, supplier_status, failure_reason, idempotency_key, expires_at, paid_at, created_at, updated_at, version, supplier_attempt_id, supplier_transaction_id, next_status_check_at FROM orders;

DROP TABLE orders;
ALTER TABLE sqlv_orders_new RENAME TO orders;

CREATE INDEX IF NOT EXISTS idx_orders_user_status ON orders(user_id, status);
CREATE INDEX IF NOT EXISTS idx_orders_pending ON orders(status, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS ux_orders_supplier_attempt ON orders(supplier_attempt_id) WHERE supplier_attempt_id <> '';
CREATE INDEX IF NOT EXISTS idx_orders_status_check ON orders(next_status_check_at) WHERE next_status_check_at IS NOT NULL;

CREATE TABLE payments (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL UNIQUE REFERENCES orders(id) ON DELETE CASCADE,
  provider TEXT NOT NULL DEFAULT 'kasera',
  amount INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending',
  invoice_id TEXT NOT NULL DEFAULT '',
  invoice_url TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  expires_at DATETIME,
  paid_at DATETIME,
  provider_ref TEXT NOT NULL DEFAULT '',
  response_redacted TEXT NOT NULL DEFAULT '',
  currency TEXT NOT NULL DEFAULT 'IDR',
  live_mode INTEGER,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO payments (id, order_id, provider, amount, status, invoice_id, invoice_url, instructions, expires_at, paid_at, provider_ref, response_redacted, currency, live_mode, created_at, updated_at)
SELECT id, order_id, provider, amount, status, invoice_id, invoice_url, instructions, expires_at, paid_at, provider_ref, response_redacted, currency, live_mode, created_at, updated_at FROM sqlv_payments_backup;
DROP TABLE sqlv_payments_backup;

CREATE TABLE refunds (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL REFERENCES orders(id),
  amount INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'requested',
  provider_ref TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO refunds (id, order_id, amount, status, provider_ref, reason, created_at, updated_at)
SELECT id, order_id, amount, status, provider_ref, reason, created_at, updated_at FROM sqlv_refunds_backup;
DROP TABLE sqlv_refunds_backup;
