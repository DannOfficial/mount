# Instalasi dan Database

## Prasyarat

- Go 1.26 atau lebih baru, sesuai `go.mod`.
- CGO aktif (`CGO_ENABLED=1`).
- Compiler C:
  - Windows: MinGW-w64 GCC yang kompatibel dengan arsitektur Go.
  - Linux: `build-essential`.
- Port HTTP yang tersedia, default `8080`.
- Direktori penyimpanan yang dapat ditulis proses aplikasi.

Aplikasi tidak memerlukan server PostgreSQL, MySQL, atau Redis. SQLite adalah database utama dan antrean job disimpan di tabel SQLite.

## Windows / Git Bash

Pastikan GCC terlihat:

```bash
gcc --version
go env CGO_ENABLED
```

Jika `CGO_ENABLED` masih `0`, set untuk perintah build:

```bash
export CGO_ENABLED=1
export CC=gcc
go build -o mount-store.exe ./cmd/server
```

Jika compiler tidak berada di `PATH`, gunakan path absolut pada `CC`. Jangan mengubah konfigurasi Git atau environment sistem hanya untuk menghindari CGO.

## Linux

```bash
sudo apt-get update
sudo apt-get install -y build-essential ca-certificates
export CGO_ENABLED=1
go build -o mount-store ./cmd/server
```

## Konfigurasi pertama

```bash
isi file .env langsung (contoh variabel ada di README)
```

Atur minimal:

- `APP_URL`: URL publik yang digunakan browser dan callback OAuth.
- `DB_PATH`: path file SQLite, relatif terhadap working directory proses.
- `ADMIN_EMAIL` dan `ADMIN_PASSWORD`: opsional, hanya untuk membuat admin pertama.
- `PAYMENT_MODE=disabled`: default aman sebelum kredensial resmi tersedia.

Untuk development, `APP_SECRET` boleh kosong. Untuk production, wajib minimal 32 karakter dan sebaiknya dibuat dengan generator kriptografis:

```bash
openssl rand -hex 32
```

Jangan menyalin contoh secret sebagai secret produksi.

## Startup dan migrasi

```bash
go run ./cmd/server
```

Urutan startup:

1. Memuat `.env` dari working directory.
2. Membuat direktori database dan membuka SQLite.
3. Menerapkan WAL, foreign key, busy timeout, synchronous, dan connection pool.
4. Menjalankan migrasi SQL ter-embed.
5. Membuat admin bootstrap bila email belum ada.
6. Menjalankan worker dan scheduler.
7. Membuka HTTP server pada `:<PORT>`.

Migrasi yang sudah diterapkan tidak boleh diedit. Runner membandingkan checksum file; file yang hilang atau berubah menyebabkan startup gagal. Perbaikan harus berupa migrasi baru. Selalu backup database sebelum upgrade dan uji restore pada salinan.

## Database persisten

Default:

```text
./storage/mount_store.db
```

File `-wal` dan `-shm` adalah bagian dari operasi SQLite WAL. Jangan menghapusnya ketika proses berjalan. Untuk backup aman, gunakan fitur Database Manager yang melakukan checkpoint, `VACUUM INTO`, dan integrity check, atau hentikan proses lalu salin seluruh set file terkait.

Karakteristik yang diterapkan:

- WAL mode.
- `PRAGMA foreign_keys=ON`.
- Busy timeout 5 detik.
- Transaksi write langsung untuk operasi yang memerlukan konsistensi.
- Connection pool maksimum empat koneksi.
- Gate database tingkat proses untuk koordinasi request/worker dan restore.
- Unique constraint untuk idempotency checkout, invoice provider, attempt supplier, event webhook per provider, refund per order, dan dedupe job/broadcast.

SQLite memiliki satu writer. Request jaringan ke supplier/payment dilakukan di luar transaksi database; state attempt dipersistenkan sebelum request dan hasil diterapkan melalui transaksi singkat.

## Backup dan restore

1. Buka `/admin/database` sebagai admin.
2. Buat backup dan unduh hasilnya ke penyimpanan aman.
3. Untuk restore, unggah file backup dan berikan konfirmasi tambahan.
4. Aplikasi memvalidasi integritas file staging sebelum mengganti database.
5. Safety backup disimpan; jika aktivasi gagal, database lama dikembalikan.
6. Jika rollback juga gagal, gate tetap terkunci dan request gagal tertutup dengan HTTP 503 sampai operator memeriksa database.

Backup dapat berisi data pelanggan dan harus dilindungi sebagai data sensitif. Jangan menyimpan backup di direktori publik web.

## Smoke test lokal

Setelah server berjalan:

```bash
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
curl http://localhost:8080/api/v1/products
```

- `/healthz` menunjukkan proses hidup.
- `/readyz` menjalankan integrity check SQLite dan mengembalikan 503 bila database tidak sehat.
- `/api/v1/products` mengembalikan katalog aktual; awalnya boleh kosong karena tidak ada produk dummy yang di-seed.

Buat kategori dan produk asli melalui `/admin/products` dan `/admin/categories`, lalu uji katalog, detail produk, checkout dengan payment disabled, riwayat order, dan isolasi akun.

## Produksi

Sebelum deployment:

- Gunakan HTTPS melalui reverse proxy.
- Set `APP_ENV=production`, `APP_URL` HTTPS, dan `APP_SECRET` yang kuat.
- Batasi akses direkt ke port backend.
- Simpan `.env` di secret manager atau file berpermission ketat.
- Gunakan volume persisten untuk `DB_PATH`.
- Konfigurasi log, monitoring, backup terjadwal eksternal, dan uji restore berkala.
- Jangan menjalankan lebih dari satu instance aplikasi terhadap file SQLite yang sama.

Instruksi Docker/Nginx: [deployment.md](deployment.md).
