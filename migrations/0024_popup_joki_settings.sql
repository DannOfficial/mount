-- 0024: konfigurasi popup/dialog website (sumber gambar = banner studio) + default pengaturan joki.
INSERT OR IGNORE INTO settings(key, value, category, updated_at) VALUES
  ('login_popup_config', '{}', 'website', CURRENT_TIMESTAMP);
UPDATE settings SET value = 'true' WHERE key = 'joki_evidence_required' AND (value = '' OR value IS NULL);
