ALTER TABLE notifications ADD COLUMN broadcast_id TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_broadcast_user ON notifications(broadcast_id, user_id);

ALTER TABLE background_jobs ADD COLUMN dedupe_key TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_dedupe ON background_jobs(dedupe_key) WHERE dedupe_key <> '';
