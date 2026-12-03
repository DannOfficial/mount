-- 0021: Joki Rank — konfigurasi produk, bukti penyelesaian, sesi unggah
-- Telegram, dan foto ter-staging. Semua tabel baru aman dijalankan berulang
-- (IF NOT EXISTS) dan memakai foreign key ke orders.

-- 1) Konfigurasi khusus produk Joki Rank (JSON):
--    {game, current_rank, target_rank, current_tier, target_tier, server,
--     eta_text, requires_account, requires_zone, security_note, instructions}
ALTER TABLE products ADD COLUMN joki_config TEXT NOT NULL DEFAULT '';

-- 2) Bukti penyelesaian pesanan (screenshot hasil joki dsb.).
CREATE TABLE IF NOT EXISTS order_evidence (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  uploaded_by TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'admin',
  file_path TEXT NOT NULL,
  file_id TEXT,
  mime_type TEXT NOT NULL DEFAULT 'image/jpeg',
  size_bytes INTEGER NOT NULL DEFAULT 0,
  caption TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_order_evidence_order ON order_evidence(order_id, created_at);
-- Cegah duplikasi bukti Telegram (file_id unik per unggahan).
CREATE UNIQUE INDEX IF NOT EXISTS idx_order_evidence_file_id
  ON order_evidence(file_id) WHERE file_id IS NOT NULL AND file_id != '';

-- 3) Sesi unggah Telegram: admin diminta bukti setelah menandai selesai.
--    State mesin percakapan tersimpan di database (tahan restart bot).
CREATE TABLE IF NOT EXISTS telegram_upload_sessions (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  admin_chat_id INTEGER NOT NULL,
  state TEXT NOT NULL DEFAULT 'awaiting_completion_evidence',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  expires_at DATETIME NOT NULL,
  completed_at DATETIME,
  cancelled_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_tg_upload_admin ON telegram_upload_sessions(admin_chat_id, state);
CREATE INDEX IF NOT EXISTS idx_tg_upload_order ON telegram_upload_sessions(order_id);
-- Satu sesi menunggu bukti aktif per pesanan (cegah permintaan ganda).
CREATE UNIQUE INDEX IF NOT EXISTS idx_tg_upload_one_pending
  ON telegram_upload_sessions(order_id) WHERE state = 'awaiting_completion_evidence';

-- 4) Foto ter-staging: admin mengirim foto saat MEMILIKI beberapa sesi aktif;
--    bot meminta memilih pesanan lalu memasangkan foto yang tersimpan ini.
CREATE TABLE IF NOT EXISTS telegram_staged_photos (
  id TEXT PRIMARY KEY,
  chat_id INTEGER NOT NULL,
  file_id TEXT NOT NULL,
  is_document INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_tg_staged_chat ON telegram_staged_photos(chat_id, created_at);
