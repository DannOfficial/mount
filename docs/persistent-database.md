# Database persisten (Vercel + libSQL/Turso)

## Masalah yang diselesaikan

Deployment Vercel menjalankan aplikasi sebagai serverless function: setiap
instance membuka SQLite di `/tmp`, yang **ter-reset setiap kali instance
cold-start atau di-redeploy**. Akibatnya:

- Pesanan yang sudah dibuat bisa **hilang** — link `/orders/:id/pay` lama
  balasannya 404.
- Perubahan setting admin dan pesanan baru menguap saat instance di-restart.

Solusinya: satu database SQLite bersama di cloud (libSQL / Turso). Semua
instance membaca-menulis ke database yang sama, sehingga data bertahan selamanya.

## Setup (5 menit, gratis)

1. Buat akun di <https://turso.tech> (free tier: cukup untuk toko kecil).
2. Buat database:
   ```bash
   turso db create mount-store
   turso db show mount-store --url      # salin URL libsql://...
   turso db tokens create mount-store   # salin authToken
   ```
3. Gabungkan menjadi satu URL:
   ```
   libsql://mount-store-<anda>.turso.io?authToken=<token>
   ```
4. Set sebagai environment variable di Vercel (Project → Settings →
   Environment Variables):
   - `LIBSQL_URL` = URL di atas

   (`DATABASE_URL` juga dikenali selama skemanya `libsql://`, `https://`,
   `wss://`, atau `ws://`.)
5. Deploy ulang. Saat boot pertama, aplikasi otomatis:
   - menjalankan migrasi schema, lalu
   - menyalin katalog dari seed ter-embed (kategori, produk, metode
     pembayaran, setting) **hanya jika database masih kosong**.

Setelah itu semua pesanan, pembayaran, dan perubahan setting tersimpan
permanen — `/orders/:id/pay` tidak akan 404 lagi karena datanya tidak hilang.

## Perilaku

- Tanpa `LIBSQL_URL`/`DATABASE_URL` remote → aplikasi memakai SQLite lokal di
  `DB_PATH` (mode development / single host, perilaku lama).
- PRAGMA WAL dan kawan-kawannya hanya relevan untuk file lokal dan dilewati
  pada koneksi remote.
- `Admin → Database` tetap bisa dipakai untuk backup/restore JSON; integrity
  check otomatis dilewati pada database remote (tidak berlaku via HTTP).
- Satu-satunya batasan: katalog seed hanya disalin sekali. Produk baru,
  perubahan harga, dan kategori yang dibuat lewat admin tersimpan di remote
  dan **tidak** ditimpa oleh seed berikutnya.

## Menguji koneksi

```bash
curl -s https://www.mountstore.my.id/healthz
```

Kalau `LIBSQL_URL` salah, boot akan gagal dengan pesan `koneksi libsql gagal`
di log function — perbaiki URL-nya lalu deploy ulang.

## Pemulihan otomatis di server/VPS lokal

Mulai versi ini, saat aplikasi dijalankan langsung (bukan serverless), jika
file database di `DB_PATH` tidak ada, katalog dari seed ter-embed (produk,
kategori, pengaturan, akun admin) otomatis disalin ke lokasi tersebut saat
boot. Database yang sudah ada tidak pernah ditimpa. Akun admin juga selalu
dibuat/dipromosikan ulang dari `ADMIN_EMAIL` + `ADMIN_PASSWORD` setiap boot.
