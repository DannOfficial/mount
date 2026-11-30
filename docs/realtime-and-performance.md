# Realtime, asset pipeline (Rust), dan UI console

## Realtime (SSE)

Semua perubahan status pesanan kini dikirim langsung ke browser tanpa reload:

| Halaman | Endpoint | Efek |
| --- | --- | --- |
| Halaman bayar `/orders/:id/payment` & `/orders/:id/pay` | `GET /api/v1/orders/:id/events` | Toast status + auto-refresh saat `payment.paid` / `payment.expired` masuk |
| Dashboard pelanggan | `GET /api/v1/events` | Badge notifikasi + toast |
| Semua halaman admin | `GET /admin/api/events` | Toast "Pesanan MS-… dibayar/diproses" + refresh aman (tidak reload saat admin sedang mengetik) |

Sumber event: checkout, webhook Kasera (`payment.paid` / `payment.expired` /
`payment.failed`), hasil supplier (diproses/gagal/selesai), top-up saldo.
Koneksi SSE melepas slot database lebih dulu (`ReleaseDatabaseGate`) sehingga
tidak menghabiskan pool SQLite; heartbeat 25 detik menjaga koneksi tetap hidup.

## Asset pipeline — Rust (`tools/perf/mount-assets`)

`mount-assets` adalah binary Rust yang berjalan **saat build**, bukan runtime,
karena pekerjaannya murni CPU-bound byte crunching:

1. Minify semua CSS (komentar + whitespace, semantics-preserving).
2. Tulis versi `.gz` (gzip level maksimal) untuk semua aset teks
   (css/js/svg) — server Go menyajikannya langsung dengan
   `Content-Encoding: gzip` tanpa kompresi on-the-fly.
3. Sinkronkan `web/static` → `public/static` supaya edge Vercel dan filesystem
   ter-embed Go **selalu identik** (mencegah bug CSS basah/stale seperti yang
   sempat terjadi di production).
4. Tulis `asset-manifest.json` berisi SHA-256 + ukuran tiap aset.

Hasil terukur pada katalog aset saat ini: **ukuran wire turun ~74%**
(269 KB → 68 KB).

Menjalankan:

```bash
scripts/build-assets.sh           # proses + sync + manifest
scripts/build-assets.sh --check   # CI: gagal jika ada aset basi
```

## Lapisan konsol admin (admin.css v2)

- **Filter bar** grid seragam: tinggi input identik, date picker dark-mode,
  tombol Filter + Reset sebagai satu grup tombol.
- **Tab filter** (Semua Pesanan / Joki Akun) jadi segmented control.
- **Tabel**: header lebih terbaca, hover baris, angka/total rata kanan
  (`class="num"`), kolom aksi rapat (`text-button.sm`).
- **Empty state** kontekstual: "tidak cocok filter + Reset Filter" vs "belum
  ada transaksi".
- Semua aturan di-scope `.admin-page` sehingga storefront tidak terpengaruh.
