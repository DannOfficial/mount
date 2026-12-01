-- QRIS MOUNT STORE menjadi satu-satunya payment gateway (Kasera dihapus total).
UPDATE settings SET value = '"qris"' WHERE key = 'payment_provider';
DELETE FROM settings WHERE key IN ('kasera_api_key', 'kasera_base_url', 'kasera_webhook_secret');

-- Nominal unik per pesanan aktif agar webhook QRIS bisa mencocokkan pembayaran otomatis.
INSERT OR IGNORE INTO settings (key, value, updated_at) VALUES ('qris_unique_amount', '"true"', CURRENT_TIMESTAMP);

-- Pesanan kasera lama yang masih pending tidak bisa dibayar lagi — tandai kedaluwarsa
-- agar pembeli bisa membuat invoice QRIS baru dari halaman pembayaran.
UPDATE payments SET status = 'expired', updated_at = CURRENT_TIMESTAMP
WHERE provider = 'kasera' AND status = 'pending';
UPDATE payments SET provider = 'qris' WHERE provider = 'kasera' AND status IN ('paid', 'refunded');

-- Tabel pencairan saldo admin ke GoPay via hotelmurah.com.
CREATE TABLE IF NOT EXISTS payouts (
  id TEXT PRIMARY KEY,
  admin_id TEXT NOT NULL,
  target_number TEXT NOT NULL,
  product_id TEXT NOT NULL,
  product_name TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL DEFAULT 'hotelmurah',
  provider_ref TEXT NOT NULL DEFAULT '',
  amount INTEGER NOT NULL DEFAULT 0,
  fee INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'pending',
  note TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_payouts_admin ON payouts(admin_id);
CREATE INDEX IF NOT EXISTS idx_payouts_status ON payouts(status);
