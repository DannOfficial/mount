CREATE TABLE email_templates (
  id TEXT PRIMARY KEY,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  subject TEXT NOT NULL,
  body TEXT NOT NULL,
  variables TEXT NOT NULL DEFAULT '[]',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE email_delivery_logs (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL UNIQUE REFERENCES background_jobs(id) ON DELETE CASCADE,
  template_code TEXT NOT NULL,
  recipient TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'queued',
  attempts INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  accepted_at DATETIME
);
CREATE INDEX idx_email_delivery_logs_status_created ON email_delivery_logs(status, created_at DESC);
CREATE INDEX idx_email_delivery_logs_recipient ON email_delivery_logs(recipient);
CREATE INDEX idx_email_delivery_logs_template ON email_delivery_logs(template_code);

INSERT OR IGNORE INTO email_templates (id, code, name, subject, body, variables) VALUES
  ('email-template-verify', 'auth.verify_email', 'Verifikasi Email', 'Verifikasi email MOUNT STORE', '<div style="font-family:Arial,sans-serif;max-width:640px;margin:auto;background:#090f20;color:#eef4ff;padding:32px;border-radius:18px"><span style="color:#52a8ff;font-weight:700">MOUNT STORE</span><h1>Verifikasi akun</h1><p>Halo {{.name}}, verifikasi alamat email Anda melalui tautan berikut.</p><p><a href="{{.url}}">Verifikasi email</a></p><p style="font-size:13px;color:#9aa9c3">Tautan berlaku 24 jam. Jika Anda tidak membuat akun, abaikan email ini.</p></div>', '["name","url"]'),
  ('email-template-welcome', 'auth.welcome', 'Selamat Datang', 'Selamat datang di MOUNT STORE', '<div style="font-family:Arial,sans-serif;max-width:640px;margin:auto;background:#090f20;color:#eef4ff;padding:32px;border-radius:18px"><span style="color:#52a8ff;font-weight:700">MOUNT STORE</span><h1>Akun Anda siap</h1><p>Halo {{.name}}, akun MOUNT STORE Anda sudah siap digunakan.</p><p><a href="{{.url}}">Buka dashboard</a></p></div>', '["name","url"]'),
  ('email-template-reset', 'auth.password_reset', 'Reset Password', 'Reset password MOUNT STORE', '<div style="font-family:Arial,sans-serif;max-width:640px;margin:auto;background:#090f20;color:#eef4ff;padding:32px;border-radius:18px"><span style="color:#52a8ff;font-weight:700">MOUNT STORE</span><h1>Reset password</h1><p>Halo {{.name}}, gunakan tautan berikut untuk membuat password baru.</p><p><a href="{{.url}}">Reset password</a></p><p style="font-size:13px;color:#9aa9c3">Tautan berlaku 1 jam. Jika Anda tidak meminta reset, abaikan email ini.</p></div>', '["name","url"]'),
  ('email-template-broadcast', 'broadcast.default', 'Broadcast Email', '[MOUNT STORE] {{.title}}', '<div style="font-family:Arial,sans-serif;max-width:640px;margin:auto;background:#090f20;color:#eef4ff;padding:32px;border-radius:18px"><span style="color:#52a8ff;font-weight:700">MOUNT STORE</span><h1 style="font-size:24px">{{.title}}</h1><p style="line-height:1.7;white-space:pre-wrap">{{.message}}</p>{{if .unsubscribe_url}}<p style="font-size:13px;color:#9aa9c3"><a style="color:#52a8ff" href="{{.unsubscribe_url}}">Berhenti menerima email promosi</a></p>{{end}}</div>', '["title","message","unsubscribe_url"]');
