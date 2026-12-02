# MOUNT STORE

Platform digital marketplace berbasis Golang, Gin, SQLite3 CGO, dan frontend HTML/CSS/JavaScript yang di-embed dalam binary. Proyek ini dirancang untuk transaksi nyata: data katalog, pengguna, pesanan, pembayaran, notifikasi, broadcast, job, dan statistik berasal dari SQLite atau respons provider resmi.

## Status implementasi

> **Penting — hosting:** aplikasi ini adalah server Go long-running dengan worker, SQLite, dan sesi bot. Deployment Vercel serverless bukan target produksi yang didukung: filesystem instance tidak persisten dan proses/background worker tidak dijamin hidup. Gunakan Docker Compose pada VPS/container host dengan volume persisten. Lihat [panduan deployment](docs/deployment.md). File `.env` tidak boleh di-commit.

- Backend, database persisten, migrasi, autentikasi email/password, Google OAuth, SMTP, dashboard pelanggan/admin, katalog, checkout, supplier adapter, pembayaran, webhook, worker, SSE, broadcast, marquee, backup/restore, dan audit sudah diimplementasikan.
- **Pemrosesan pesanan dua mode** (per produk): otomatis via supplier, atau manual oleh admin dengan alur review → setujui → proses → selesai, timeline pesanan, dan notifikasi bot WhatsApp + Telegram (tombol aksi admin). Lihat [docs/ORDER_FULFILLMENT.md](docs/ORDER_FULFILLMENT.md).
- **Cloudflare dua lapis**: Turnstile (aplikasi, aktif) + Managed Challenge edge (konfigurasi pemilik domain, lihat [docs/CLOUDFLARE.md](docs/CLOUDFLARE.md)). Aplikasi tidak meniru halaman Cloudflare.
- **Keamanan konfigurasi**: file `.env` TIDAK lagi di-track git (pernah bocor di repo publik — rotasi kredensial wajib, lihat [docs/DEPLOYMENT_ENV.md](docs/DEPLOYMENT_ENV.md)). Contoh konfigurasi: `.env.example`.
- **Pipeline aset**: `python3 scripts/build_assets.py` menyinkronkan `web/static` → `public/static` (Vercel) dan membuat ulang semua `.gz` + manifest. Handler Go memverifikasi `.gz` tidak basi dan otomatis kompres on-the-fly bila basi.
- Kredensial resmi sudah dikonfigurasi lokal. Sinkronisasi katalog Digiflazz `/price-list` telah diverifikasi read-only; transaksi supplier, invoice, pembayaran, dan refund live belum dijalankan.
- Tidak ada data dummy produksi, saldo simulasi, respons supplier palsu, atau status pembayaran palsu. Katalog publik berasal dari daftar harga resmi Digiflazz.
- Pembayaran memakai QRIS merchant milik sendiri: string QRIS ditempel admin, nominal unik per invoice, dan webhook `/webhooks/qris` (HMAC-SHA256) menandai pesanan lunas otomatis. Saldo MOUNT STORE bisa dipakai semua pengguna terdaftar.
- Status pengujian terperinci dan batas verifikasi ada di [docs/testing.md](docs/testing.md).

## Teknologi utama

| Area | Implementasi |
|---|---|
| Backend | Go 1.26+, Gin, REST API |
| Database | SQLite3 CGO, `github.com/mattn/go-sqlite3`, GORM |
| Migrasi | SQL ter-embed, checksum SHA-256, transaksi dan ledger |
| Frontend | Template Go, CSS responsif, JavaScript, SVG maskot semut |
| Auth | Argon2id, session opaque di database, CSRF, RBAC |
| Realtime | Server-Sent Events untuk notifikasi pengguna |
| Supplier | Adapter Digiflazz dan Miracle Gaming |
| Pembayaran | QRIS dinamis + webhook bertanda tangan, saldo MOUNT STORE, pencairan GoPay via hotelmurah.com |
| Email | SMTP STARTTLS, antrean dan retry |
| Deployment | Binary Go, Docker, Nginx reverse proxy |

## Menjalankan lokal

Prasyarat: Go 1.26 atau lebih baru, CGO aktif, dan compiler C (MinGW-w64 di Windows atau GCC di Linux).

```bash
isi file .env langsung (lihat daftar variabel di bawah)
# Isi APP_SECRET untuk production; untuk development boleh kosong.
# Isi ADMIN_EMAIL dan ADMIN_PASSWORD hanya jika ingin bootstrap admin pertama.

go run ./cmd/server
```

Buka `http://localhost:8080`. Database dibuat otomatis di `./storage/mount_store.db`, dan seluruh migrasi diterapkan saat startup.

Bootstrap admin hanya berjalan jika email belum terdaftar. Variabel bootstrap tidak mengubah password atau role akun yang sudah ada; hapus password bootstrap dari environment setelah penggunaan.

Panduan lengkap: [docs/installation.md](docs/installation.md).

## Konfigurasi

Isi file `.env` langsung sesuai kebutuhan. Secret tidak boleh dimasukkan ke source code, frontend, log, atau repository.

Variabel penting:

```env
APP_ENV=development
APP_URL=http://localhost:8080
APP_SECRET=
PORT=8080
DB_PATH=./storage/mount_store.db

ADMIN_EMAIL=
ADMIN_PASSWORD=

PAYMENT_MODE=disabled
KASERA_API_KEY=
KASERA_BASE_URL=
KASERA_WEBHOOK_SECRET=

DIGIFLAZZ_USERNAME=
DIGIFLAZZ_API_KEY=
DIGIFLAZZ_BASE_URL=https://api.digiflazz.com/v1
DIGIFLAZZ_WEBHOOK_SECRET=

MIRACLE_GAMING_API_KEY=
MIRACLE_GAMING_BASE_URL=
```

Daftar lengkap dan aturan production: [docs/configuration.md](docs/configuration.md).

## Verifikasi

```bash
go fmt ./...
go vet ./...
go build ./...
```

File `_test.go` telah dihapus atas permintaan pemilik proyek, sehingga suite unit/integration dan race detector tidak lagi tersedia. Verifikasi runtime dilakukan melalui build, static analysis, smoke test, browser test, dan sync katalog read-only; transaksi provider live tetap memerlukan persetujuan eksplisit.

## Dokumentasi

- [Instalasi dan database](docs/installation.md)
- [Konfigurasi environment](docs/configuration.md)
- [Arsitektur dan model data](docs/architecture.md)
- [Referensi API](docs/api.md)
- [Integrasi supplier, QRIS, dan pencairan GoPay](docs/providers.md)
- [Deployment Docker/Nginx](docs/deployment.md)
- [Pengujian dan status verifikasi](docs/testing.md)
- [Database persisten untuk Vercel (libSQL/Turso)](docs/persistent-database.md)
- [Realtime, asset pipeline Rust, dan UI console](docs/realtime-and-performance.md)

## Aturan transaksi yang dipertahankan

1. Pembayaran hanya dianggap berhasil setelah webhook resmi terverifikasi atau status resmi hasil rekonsiliasi.
2. Redirect pembayaran dan respons create invoice tidak pernah menjadi bukti pembayaran.
3. Webhook diverifikasi, dicatat, diproses idempoten, dan dilindungi replay.
4. Attempt supplier disimpan sebelum request jaringan; request tidak diulang ketika status belum diketahui.
5. Tidak ada fallback supplier setelah attempt dibuat.
6. Efek sukses dan kegagalan supplier diterapkan atomik bersama perubahan order.
7. Harga modal, ID supplier, SKU internal, referensi provider, dan secret tidak diekspos ke API pelanggan.

## Lisensi dan konfigurasi rahasia

Belum ada lisensi yang ditetapkan. Jangan commit `.env`, database runtime, backup, log, password uji, atau kredensial provider. Operasi restore dan backup harus dilakukan dengan konfirmasi serta verifikasi integritas.
