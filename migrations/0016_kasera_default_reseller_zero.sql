-- Use Kasera for new and existing installations unless the owner selected another provider.
UPDATE settings SET value = '"kasera"' WHERE key = 'payment_provider' AND value = '"local"';

-- Reseller activation starts at Rp0. Admin may configure a paid price later.
UPDATE settings SET value = '0' WHERE key = 'reseller_plan_price' AND value = '100000';
