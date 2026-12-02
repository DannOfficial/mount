-- 0020: Sistem pemrosesan pesanan manual (first-class).
-- 1) products.fulfillment_mode: 'auto' (supplier otomatis) | 'manual' (dikerjakan admin).
-- 2) orders: snapshot fulfillment_mode + catatan admin + info pengiriman + reviewer.
-- 3) Tabel order_events: timeline lengkap setiap perubahan status pesanan.

ALTER TABLE products ADD COLUMN fulfillment_mode TEXT NOT NULL DEFAULT 'auto';

ALTER TABLE orders ADD COLUMN fulfillment_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN admin_note TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN delivery_info TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN reviewed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN reviewed_at DATETIME;

CREATE TABLE IF NOT EXISTS order_events (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  event TEXT NOT NULL,
  actor_id TEXT NOT NULL DEFAULT '',
  actor_name TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_order_events_order ON order_events(order_id, created_at);

-- Status pesanan baru (pending_review/approved/rejected) tidak butuh kolom:
-- orders.status sudah TEXT. Produk joki lama dimigrasi ke mode manual.
UPDATE products SET fulfillment_mode = 'manual' WHERE LOWER(name) LIKE '%joki%';
