-- 0012: payment methods (manual transfer/QRIS), reseller program, local payment settings.

CREATE TABLE IF NOT EXISTS payment_methods (
  id TEXT PRIMARY KEY,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  type TEXT NOT NULL DEFAULT 'ewallet',
  logo TEXT NOT NULL DEFAULT '',
  account_number TEXT NOT NULL DEFAULT '',
  account_name TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  fee_flat INTEGER NOT NULL DEFAULT 0,
  fee_percent REAL NOT NULL DEFAULT 0,
  min_amount INTEGER NOT NULL DEFAULT 0,
  max_amount INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_payment_methods_active ON payment_methods(active, sort_order);

-- Struktur metode dibuat otomatis (nonaktif) agar admin mengisi nomor rekening/
-- nomor e-wallet resmi dari halaman /admin/payments. Tidak ada data palsu aktif.
INSERT OR IGNORE INTO payment_methods(id, code, name, type, logo, sort_order, active) VALUES
  ('pm-qris', 'qris', 'QRIS — Semua aplikasi bank/e-wallet', 'qris', '/static/images/payments/qris.svg', 1, 0),
  ('pm-dana', 'dana', 'DANA', 'ewallet', '/static/images/payments/dana.svg', 2, 0),
  ('pm-gopay', 'gopay', 'GoPay / Gojek', 'ewallet', '/static/images/payments/gopay.svg', 3, 0),
  ('pm-ovo', 'ovo', 'OVO', 'ewallet', '/static/images/payments/ovo.svg', 4, 0),
  ('pm-shopeepay', 'shopeepay', 'ShopeePay', 'ewallet', '/static/images/payments/shopeepay.svg', 5, 0),
  ('pm-bca', 'bca', 'Bank BCA', 'bank', '/static/images/payments/bca.svg', 6, 0),
  ('pm-bni', 'bni', 'Bank BNI', 'bank', '/static/images/payments/bni.svg', 7, 0),
  ('pm-bri', 'bri', 'Bank BRI', 'bank', '/static/images/payments/bri.svg', 8, 0),
  ('pm-mandiri', 'mandiri', 'Bank Mandiri', 'bank', '/static/images/payments/mandiri.svg', 9, 0),
  ('pm-alfamart', 'alfamart', 'Alfamart / Alfamidi', 'retail', '/static/images/payments/alfamart.svg', 10, 0);

ALTER TABLE users ADD COLUMN reseller_until DATETIME NULL;

INSERT OR IGNORE INTO settings(key, value, category) VALUES
  ('payment_provider', '"local"', 'payment'),
  ('qris_v2_string', '""', 'payment'),
  ('qris_v2_merchant_name', '""', 'payment'),
  ('qris_v2_amount_mode', '"invoice"', 'payment'),
  ('reseller_enabled', 'true', 'business'),
  ('reseller_plan_price', '100000', 'business'),
  ('reseller_discount_percent', '11', 'business'),
  ('reseller_plan_days', '30', 'business'),
  ('auth_rate_limit_per_minute', '60', 'security'),
  ('site_logo_url', '""', 'website');

INSERT OR IGNORE INTO categories(id, name, slug, description, icon, sort_order, active, created_at, updated_at) VALUES
  ('reseller-category', 'Reseller', 'reseller', 'Program reseller MOUNT STORE', 'reseller', 0, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

INSERT OR IGNORE INTO products(id, code, name, slug, category_id, description, image_url, product_type, capital_price, selling_price, stock, unlimited_stock, status, visible, required_fields, created_at, updated_at) VALUES
  ('reseller-plan-product', 'RESELLER-PLAN', 'Paket Join Reseller', 'join-reseller', 'reseller-category', 'Aktivasi keanggotaan reseller MOUNT STORE: harga khusus reseller untuk semua produk, hak jual kembali, dan prioritas dukungan.', '/static/images/ant-shopping.svg', 'reseller_plan', 0, 0, 0, 1, 'active', 0, '[]', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

UPDATE settings SET value = '300' WHERE key = 'rate_limit_per_minute' AND value = '120';
