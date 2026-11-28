-- 0014_whatsapp_bot.sql
-- Bot WhatsApp terintegrasi: kunci pengaturan untuk nomor admin penerima
-- notifikasi dan toggle notifikasi order. Dikelola dari halaman /admin/bot.

INSERT OR IGNORE INTO settings (key, value, category, updated_at) VALUES
  ('bot_admin_numbers', '""', 'general', CURRENT_TIMESTAMP),
  ('bot_notifications', 'true', 'general', CURRENT_TIMESTAMP);
