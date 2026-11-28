ALTER TABLE broadcasts ADD COLUMN category TEXT NOT NULL DEFAULT 'announcement';
ALTER TABLE broadcasts ADD COLUMN role TEXT NOT NULL DEFAULT '';
ALTER TABLE broadcasts ADD COLUMN registered_after DATETIME;
ALTER TABLE broadcasts ADD COLUMN registered_before DATETIME;
ALTER TABLE broadcasts ADD COLUMN user_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE broadcasts ADD COLUMN deleted_at DATETIME;
ALTER TABLE broadcasts ADD COLUMN last_error TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_broadcasts_deleted_at ON broadcasts(deleted_at);

CREATE TABLE notification_preferences (
  user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  promotional_email_disabled INTEGER NOT NULL DEFAULT 0,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE broadcast_deliveries (
  id TEXT PRIMARY KEY,
  broadcast_id TEXT NOT NULL REFERENCES broadcasts(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  channel TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending',
  error TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  sent_at DATETIME,
  read_at DATETIME,
  UNIQUE(broadcast_id, user_id, channel)
);
CREATE INDEX idx_broadcast_deliveries_status ON broadcast_deliveries(broadcast_id, status);
