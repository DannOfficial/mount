-- 0021: perbaiki form checkout produk Joki Rank (Mobile Legends).
--
-- Akar masalah di data lama:
--   1. Opsi dropdown "Login" (more_id) berisi karakter acak (sisa JSON yang
--      pernah di-index per karakter) sehingga pelanggan tidak bisa memilih
--      metode login dengan benar.
--   2. Field User ID + Zone ID tidak ada, padahal halaman checkout sudah
--      menerapkan gerbang "cek id + zone id" (checker ML) yang mensyaratkan
--      kedua field tersebut sebelum pesanan dibuat.
--   3. Password akun memakai nama field other_id tanpa flag sensitive
--      sehingga nilainya tersimpan plaintext, bukan tersegel AES-256-GCM.
--
-- Field set baru (nama field lama dipertahankan agar data pesanan lama tetap
-- terbaca): user_id, zone_id (diverifikasi checker ML), id (data akun),
-- account_password (sensitive → disegel saat checkout), more_id (login via,
-- opsi benar), another_id (request hero).

UPDATE products
SET required_fields = '[{"name":"user_id","label":"User ID (In-Game)","type":"number","placeholder":"User ID Mobile Legends, contoh 12345678","required":true},{"name":"zone_id","label":"Zone ID","type":"number","placeholder":"Zone ID, contoh 1234","required":true},{"name":"id","label":"Data Akun","type":"text","placeholder":"Email / Username / Nomor HP Moonton","required":true},{"name":"account_password","label":"Password Akun","type":"password","placeholder":"Password akun game (min. 6 karakter)","required":true,"sensitive":true},{"name":"more_id","label":"Login Via","type":"select","placeholder":"Pilih metode login","required":true,"options":[{"value":"Moonton","label":"Moonton"},{"value":"Google","label":"Google"},{"value":"Facebook","label":"Facebook"},{"value":"VK","label":"VK"},{"value":"Twitter","label":"Twitter"},{"value":"Apple ID","label":"Apple ID"}]},{"name":"another_id","label":"Request Hero","type":"text","placeholder":"Mau request apa? Minimal 3 hero","required":true}]',
    updated_at = CURRENT_TIMESTAMP
WHERE lower(brand_slug) LIKE 'joki%'
   OR lower(brand) LIKE '%joki%'
   OR lower(name) LIKE '%joki%';
