# Arsitektur dan Model Data

## Struktur

```text
cmd/server/               Composition root dan graceful shutdown
internal/
  admin/                  Guard permission admin
  config/                 Environment dan validasi konfigurasi
  database/               SQLite, migrasi, backup/integrity primitives
  domain/                 Entity dan konstanta status
  repository/             Akses data dan batas transaksi
  service/                Use case auth, commerce, admin, notification
  handler/                HTTP, JSON API, SSE, dan render halaman
  middleware/             Session, CSRF, RBAC, rate limit, security header
  security/               Hashing password dan helper keamanan
  supplier/               Kontrak adapter dan implementasi provider
  payment/qrisv2/          Generator QRIS dinamis (nominal + CRC16)
payout/hotelmurah/      Klien pencairan saldo ke GoPay
  email/                  SMTP, template, antrean, retry
  worker/                 Job, monitoring, sinkronisasi, rekonsiliasi
web/
  templates/              Halaman HTML yang di-embed
  static/                 CSS, JavaScript, dan SVG maskot
migrations/               SQL migrasi yang di-embed
```

Frontend dan migrasi dibundel melalui `go:embed`; deployment tidak memerluhkan server template terpisah.

## Lapisan dan tanggung jawab

- `domain` tidak bergantung pada Gin, GORM, atau provider.
- `repository` memiliki query dan transaksi yang menjaga invarian. Operasi yang berisiko tidak disediakan sebagai update bebas.
- `service` mengatur use case, validasi bisnis, correlation provider, dan orkestrasi.
- `handler` menangani HTTP, cookie, CSRF, response, dan DTO publik.
- `middleware` menerapkan autentikasi, otorisasi, same-origin, rate limit, header keamanan, dan gate database.
- Adapter supplier/payment hanya mengetahui kontrak provider masing-masing.
- `worker` membaca job dan state persisten; tidak menyimpan state penting hanya di memori.

## Alur checkout dan pembayaran

1. Handler memvalidasi session, CSRF, origin, dan input.
2. `CommerceService.Checkout` memeriksa produk aktif, stok, batas nominal, dan field pelanggan yang dideklarasikan.
3. Idempotency key dicek sebelum membuat order. Konflik key milik pengguna/produk lain ditolak.
4. Dalam satu transaksi, stok finite dikurangi atau tetap untuk produk `unlimited_stock`, lalu order dan payment dibuat.
5. Field pelanggan disaring; password, token, secret, API key, authorization, credential, dan field tak dikenal tidak disimpan.
6. Invoice QRIS dibuat lokal: nominal unik per pesanan disuntikkan ke string QRIS merchant.
7. Respons create tidak menandai pembayaran berhasil, walaupun status respons `succeeded`.
8. Webhook atau rekonsiliasi resmi memverifikasi correlation dan status.
9. Perubahan payment/order dan job fulfilments awal dilakukan atomik dan idempoten.

## Alur supplier

1. Hanya order berstatus pembayaran terverifikasi yang diproses.
2. Supplier dipilih dari konfigurasi aktif dan SKU produk. Supplier database ID dipetakan ke kode adapter.
3. Sebelum request jaringan, order di-claim dengan `supplier_attempt_id` unik, reference internal, status `submitting`, dan optimistic version.
4. Handler yang kalah claim tidak mengirim transaksi.
5. Attempt yang sudah ada tidak dikirim ulang. Tidak ada fallback otomatis setelah attempt dibuat.
6. Status supplier tidak dikenal, pending, transport error, atau respons tidak cocok tetap nonterminal.
7. Digiflazz tidak melakukan polling melalui endpoint create. Miracle Gaming menggunakan provider transaction ID untuk `/status`.
8. Hasil terminal diterapkan dengan compare-and-swap attempt dan version.
9. Sukses menaikkan `products.sold`; gagal/refund/cancelled membuat refund `review_required` dalam transaksi yang sama.
10. Callback supplier menggunakan transaksi webhook yang sama sehingga efek tidak terpisah dari pencatatan event.

## Tabel inti

| Area | Tabel utama |
|---|---|
| Auth | `users`, `user_sessions`, `email_verifications`, `password_resets`, `login_history`, `oauth_accounts`, `two_factor_settings` |
| Katalog | `categories`, `products`, `suppliers`, `supplier_products` |
| Transaksi | `orders`, `payments`, `webhook_events`, `supplier_transaction_logs`, `refunds` |
| Komunikasi | `notifications`, `broadcasts`, `marquee_messages`, `announcements` |
| Operasional | `settings`, `audit_logs`, `system_logs`, `supplier_sync_logs`, `background_jobs` |
| Database/health | `schema_migrations`, `database_backups`, `database_maintenance_logs`, `system_health_logs` |

Relasi penting:

- `products.category_id` wajib mengacu ke `categories`.
- `products.supplier_id` nullable dan mengacu ke `suppliers`.
- `orders.user_id` dan `orders.product_id` wajib.
- `orders.assigned_supplier` nullable; sebelum assignment disimpan sebagai SQL `NULL`, bukan foreign key kosong.
- `payments.order_id` unik.
- `webhook_events` memiliki identitas unik per `(provider, event_id)` untuk event nonkosong.
- `refunds.order_id` unik untuk mencegah refund review ganda.
- `notifications.broadcast_id` dan `user_id` unik per penerima broadcast.
- `background_jobs.dedupe_key` unik untuk key nonkosong.

## Status order

| Status | Arti |
|---|---|
| `pending_payment` | Order dibuat, pembayaran belum terverifikasi |
| `paid` | Pembayaran resmi terverifikasi, menunggu fulfilments |
| `processing` | Attempt supplier sedang diproses atau dipantau |
| `completed` | Supplier melaporkan sukses |
| `failed` | Supplier gagal/refund/cancelled atau kegagalan terminal |
| `expired` | Pembayaran kedaluwarsa berdasarkan status resmi |
| `cancelled` | Dibatalkan |

Pembayaran terlambat dapat mengubah `payment_status` menjadi `paid` tanpa menurunkan status order terminal. Job fulfilments tidak dibuat untuk order yang sudah terminal.

## Batas privasi

API publik menggunakan DTO eksplisit. Field berikut tidak dikirim ke pelanggan:

- harga modal;
- supplier ID, supplier name, dan supplier SKU produk;
- assigned supplier, attempt ID, supplier reference, provider transaction ID, next-check internal, dan version order;
- idempotency key;
- live mode dan provider reference payment;
- response mentah atau log supplier;
- pesan error supplier mentah.

Halaman detail pelanggan tidak menerima log supplier. Pesan kegagalan diganti dengan pesan dukungan yang aman; detail provider tetap tersedia di dashboard admin.

## SQLite dan konsistensi

- Migrasi dijalankan dalam transaksi `BEGIN IMMEDIATE` dan checksum-nya dicatat.
- Gate proses mengoordinasikan request/worker dengan restore.
- SSE melepas gate setelah koneksi awal agar stream tidak menahan akses database.
- Restore melakukan staging, integrity check, aktivasi, safety backup, dan rollback.
- Optimistic version mencegah callback lama menimpa status baru.
- Unique constraint dan compare-and-swap menjadi lapisan pertahanan tambahan selain logika service.

Satu instance aplikasi per file SQLite direkomendasikan. Untuk multi-instance, gunakan desain storage terpusat dan pengujian concurrency tersendiri; jangan berbagi file SQLite melalui network filesystem.
