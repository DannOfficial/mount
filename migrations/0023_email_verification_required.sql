-- 0023: verifikasi email wajib untuk pendaftaran baru.
-- Akun lama tidak terpengaruh: saat fitur masih opsional semua akun dibuat
-- dengan email_verified = 1 (auth.go) sehingga tidak ada pengguna eksisting
-- yang terkunci oleh perubahan default ini.
UPDATE settings SET value = 'true' WHERE key = 'email_verification_required' AND value = 'false';
