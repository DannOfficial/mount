-- 0015_ui_settings.sql
-- Settings baru untuk kustomisasi UI: navbar kustom, favicon, dan
-- gambar pratinjau (og:image). INSERT OR IGNORE agar idempotent di
-- database yang sudah berjalan maupun seed DB serverless.

INSERT OR IGNORE INTO settings(key, value, category, updated_at) VALUES
  ('navbar_links', '[]', 'website', CURRENT_TIMESTAMP),
  ('favicon_url', '""', 'website', CURRENT_TIMESTAMP),
  ('og_image_url', '""', 'website', CURRENT_TIMESTAMP);
