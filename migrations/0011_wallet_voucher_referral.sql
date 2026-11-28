ALTER TABLE users ADD COLUMN balance INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN pin_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN referral_code TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN referred_by TEXT NOT NULL DEFAULT '';

CREATE TABLE wallet_transactions (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  amount INTEGER NOT NULL,
  balance_after INTEGER NOT NULL,
  reference TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_wallet_user_time ON wallet_transactions(user_id, created_at DESC);

CREATE TABLE vouchers (
  id TEXT PRIMARY KEY,
  code TEXT NOT NULL UNIQUE,
  kind TEXT NOT NULL DEFAULT 'percent',
  value INTEGER NOT NULL DEFAULT 0,
  max_discount INTEGER NOT NULL DEFAULT 0,
  min_spend INTEGER NOT NULL DEFAULT 0,
  usage_limit INTEGER NOT NULL DEFAULT 0,
  per_user_limit INTEGER NOT NULL DEFAULT 1,
  used_count INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1,
  starts_at DATETIME,
  expires_at DATETIME,
  note TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE voucher_redemptions (
  id TEXT PRIMARY KEY,
  voucher_id TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT '',
  order_id TEXT NOT NULL,
  code TEXT NOT NULL DEFAULT '',
  discount INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_voucher_redemptions ON voucher_redemptions(voucher_id, user_id);

ALTER TABLE orders ADD COLUMN discount_amount INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN voucher_code TEXT NOT NULL DEFAULT '';

INSERT OR IGNORE INTO settings(key, value, category) VALUES
  ('contact_telegram', '""', 'general'),
  ('footer_text', '"Produk digital. Pengalaman premium. Setiap transaksi tercatat dan terverifikasi."', 'website'),
  ('home_quick_buttons', '"[]"', 'website'),
  ('cs_widget_text', '"Butuh bantuan? Chat CS kami sekarang"', 'website'),
  ('wallet_topup_enabled', 'true', 'business'),
  ('wallet_topup_min', '10000', 'business'),
  ('wallet_topup_max', '10000000', 'business'),
  ('referral_enabled', 'true', 'business'),
  ('referral_bonus', '5000', 'business'),
  ('max_active_sessions', '2', 'auth');

INSERT OR IGNORE INTO categories(id, name, slug, description, icon, sort_order, active, created_at, updated_at) VALUES
  ('wallet-category', 'Saldo', 'saldo', 'Saldo akun MOUNT STORE', 'wallet', 0, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

INSERT OR IGNORE INTO products(id, code, name, slug, category_id, description, image_url, product_type, capital_price, selling_price, stock, unlimited_stock, status, visible, required_fields, created_at, updated_at) VALUES
  ('wallet-topup-product', 'SALDO-WALLET', 'Saldo MOUNT STORE', 'saldo-mount-store', 'wallet-category', 'Top up saldo akun MOUNT STORE. Saldo bisa dipakai untuk semua transaksi tanpa biaya tambahan.', '/static/images/ant-shopping.svg', 'wallet_topup', 0, 0, 0, 1, 'active', 0, '[]', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

UPDATE users SET referral_code = lower(substr(hex(randomblob(8)), 1, 8)) WHERE referral_code = '';
