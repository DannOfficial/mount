# Alur Pemrosesan Pesanan (Manual & Otomatis)

MOUNT STORE mendukung DUA mode pemrosesan pesanan. Mode ditentukan per
produk (Admin → Produk → **Mode pemrosesan**) dan disimpan sebagai snapshot
di setiap pesanan (`orders.fulfillment_mode`).

## Mode A — Otomatis (default)

```
Pesanan dibuat (pending_payment)
  → pelanggan bayar (QRIS gateway / saldo / konfirmasi manual admin)
  → payment_status=paid, status=paid
  → job order.process (worker) mengirim ke supplier (Digiflazz/Miracle)
  → status=processing → supplier berhasil → status=completed
  → gagal → status=failed (+ alasan)
```

Jaminan keamanan transaksi supplier:
- Satu pesanan = satu percobaan supplier (`supplier_attempt_id` unique).
- Respons "unknown" TIDAK diulang buta — ditunda + dicek status.
- Setelah attempt dibuat, supplier TIDAK dipindah ke supplier lain.
- Optimistic locking `version` mencegah update ganda.

## Mode B — Manual (dikerjakan admin)

```
Pesanan dibuat (pending_review, fulfillment_mode=manual)
  → notifikasi realtime ke admin (WhatsApp + Telegram + Control Center)
  → admin review: Setujui / Tolak (alasan wajib)
  → setuju → approved → admin menghubungi pelanggan (tombol WhatsApp
    langsung + salin nomor di halaman detail)
  → Mulai Proses → processing (butuh pembayaran terverifikasi)
  → Simpan Info Kirim / catat hasil pekerjaan
  → Tandai Selesai (+ info pengiriman ke pelanggan) → completed
  → pelanggan menerima notifikasi + melihat info pengiriman & timeline
```

Aturan penting:
- **Verifikasi pembayaran selalu terpisah** — tombol "Verifikasi Pembayaran"
  hanya mengubah `payment_status=paid`; tombol "Setujui" hanya mengubah
  status pesanan. Tidak ada tombol yang mengubah keduanya sekaligus.
- Semua aksi admin: hanya role admin (middleware), wajib CSRF, divalidasi
  ulang oleh state machine di server, tercatat di `audit_logs` DAN timeline
  `order_events`.
- Semua aksi **idempotent** — menyetujui pesanan yang sudah disetujui tidak
  mengubah apa pun.
- Pesanan produk **joki** otomatis masuk mode manual (kompatibilitas data
  lama; migrasi 0020 mengubah semua produk joki menjadi manual).

## State machine pesanan

```
pending_review ──(approve)──> approved ──(start)──> processing ──(complete)──> completed
      │                          │                     │
      │                          │                     └──(cancel)──> cancelled
      ├──(reject, alasan)──> rejected
      ├──(cancel)──> cancelled
      └──(bayar)──> paid ──(auto: supplier / manual: menunggu aksi admin)

Terminal: completed, rejected, failed, cancelled, expired
```

Pembayaran (`payment_status`) dan status pesanan (`status`) bergerak
independen; halaman detail admin menampilkan keduanya secara terpisah.

## Kontak pelanggan

- Checkout produk manual mewajibkan: nama, email, **nomor WhatsApp aktif**
  (dinormalisasi ke format internasional `+62…`), kanal kontak pilihan, dan
  **persetujuan eksplisit** untuk dihubungi admin.
- Nomor hanya tampil di halaman detail pesanan admin (tidak pernah di API
  publik / halaman pelanggan lain).
- Tombol "Hubungi via WhatsApp" membuka `wa.me` dengan pesan siap kirim.
- Notifikasi OTOMATIS ke pelanggan hanya lewat kanal resmi yang sudah
  terdaftar (web in-app, email). Bot WhatsApp tidak mengirim pesan massal
  ke nomor pelanggan — komunikasi pelanggan dilakukan manual oleh admin.

## Aksi dari bot (WhatsApp & Telegram)

Perintah admin (hanya nomor/chat ID terdaftar sebagai owner/admin):

| Perintah WA | Tombol Telegram | Aksi |
| --- | --- | --- |
| `approve <nomor>` | ✅ Setujui | Setujui pesanan manual |
| `tolak <nomor> <alasan>` | ❌ Tolak | Tolak pesanan |
| `proses <nomor>` | ⚙ Proses | Mulai pengerjaan |
| `selesaikan <nomor> [info]` | 🏁 Selesaikan | Tandai selesai + info kirim |
| `konfirmasi <nomor>` | (admin panel) | Verifikasi pembayaran |
| `cancelorder <nomor>` | (admin panel) | Batalkan pesanan |

Setiap aksi dari bot divalidasi ulang oleh state machine server — payload
tombol Telegram tidak pernah dipercaya begitu saja.
