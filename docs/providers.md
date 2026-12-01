# Integrasi Supplier dan Pembayaran

Dokumen ini menjelaskan kontrak yang benar-benar digunakan aplikasi. Implementasi tidak mengarang endpoint, tidak memakai respons simulasi, dan tidak melakukan transaksi berbayar tanpa persetujuan pemilik proyek.

## Prinsip bersama

1. Kredensial dibaca dari environment dan tidak dikirim ke frontend atau dicetak ke log.
2. Request supplier mendapatkan internal attempt ID sebelum panggilan jaringan.
3. Attempt yang sudah ada tidak dikirim ulang sebagai transaksi baru.
4. Status `unknown`, error transport, dan status pending tidak memicu fallback supplier.
5. Respons dikorelasikan dengan referensi, tujuan, SKU, transaksi, dan harga bila field tersebut tersedia dalam kontrak provider.
6. Webhook diverifikasi terhadap raw body sebelum JSON diproses, lalu dicatat dan diterapkan idempoten.
7. Respons create invoice bukan bukti pembayaran. Order lunas hanya berasal dari webhook resmi atau status resmi hasil rekonsiliasi.

## Digiflazz

Dokumentasi resmi: <https://developer.digiflazz.com/api/>

### Endpoint yang digunakan

| Method | Path | Fungsi |
|---|---|---|
| POST | `/price-list` | Daftar harga prepaid |
| POST | `/cek-saldo` | Saldo deposit |
| POST | `/transaction` | Pembuatan transaksi prepaid |

Adapter Digiflazz yang diimplementasikan menangani produk **prepaid**. Postpaid, hotel, deposit, dan inquiry tidak diaktifkan pada alur checkout ini.

### Sinkronisasi katalog publik

- `/price-list` tidak hanya mengisi `supplier_products`; hasil resmi juga membuat atau memperbarui kategori dan `products` yang dipakai katalog publik.
- Kode produk publik menggunakan `MS-` plus 16 karakter hash SHA-256 dari supplier ID dan SKU resmi. Slug memakai nama publik dan kode hash, bukan SKU supplier. SKU supplier asli tetap tersimpan di field internal dan tidak diekspos ke pelanggan. Produk yang sudah dipetakan ke SKU supplier yang sama mempertahankan ID, riwayat `sold`, gambar, featured/popular, dan required fields.
- Harga jual dihitung dari harga resmi plus `markup_percent` yang dapat diubah admin. Required field baru default `user_id` agar checkout memiliki tujuan transaksi.
- Stok dan status ketersediaan mengikuti `stock`, `unlimited_stock`, `buyer_product_status`, dan `seller_product_status`. Produk unlimited memakai flag eksplisit dengan stok numerik nol, bukan angka karangan. Produk nonaktif atau habis tidak ditampilkan di katalog publik.
- Impor supplier dan deaktivasi katalog stale berjalan dalam satu transaksi. Produk yang tidak ada lagi dalam katalog lengkap, atau yang memiliki harga/SKU invalid, dinonaktifkan dan disembunyikan. SKU duplikat dihitung sebagai record gagal, dan respons yang seluruhnya invalid menonaktifkan katalog supplier agar produk lama tidak tetap bisa dipesan. Mapping supplier lain tidak dihapus.
- Supplier enabled menjalankan sync pertama otomatis; sync berikutnya mengikuti `SYNC_INTERVAL_MINUTES`. Admin juga dapat memicu sync dari dashboard supplier.
- Envelope error/rate-limit Digiflazz dapat memiliki `data` berupa objek `{rc, message}`. Adapter mengembalikan error tersebut dan tidak membuat data pengganti.

### Autentikasi request

- Username dan API key dikirim pada body JSON.
- Signature request adalah MD5 hex dari `username + API key + suffix`.
- Suffix `pricelist` digunakan untuk daftar harga, `depo` untuk cek saldo, dan buyer reference ID untuk transaksi.
- `testing` hanya dikirim bila benar-benar diminta pada `TransactionRequest`.

### Callback

Endpoint aplikasi: `POST /webhooks/digiflazz`.

Header resmi:

```http
X-Hub-Signature: sha1=<hex HMAC-SHA1 atas raw body>
X-Digiflazz-Event: create
User-Agent: Digiflazz-Hookshot
```

Payload transaksi prepaid yang diproses:

```json
{
  "data": {
    "ref_id": "MS-20261125-ABCD1234",
    "customer_no": "081234567890",
    "buyer_sku_code": "sku-resmi",
    "message": "Sukses",
    "status": "Sukses",
    "rc": "00",
    "buyer_last_saldo": 100000,
    "sn": "serial-provider",
    "price": 25000
  }
}
```

- `sn` dipetakan ke serial pelanggan.
- `rc` digunakan bersama `status` untuk normalisasi.
- `ref_id`, `customer_no`, `buyer_sku_code`, dan `price` dikorelasikan dengan order dan produk.
- Identitas event webhook berasal dari hash raw body karena payload transaksi resmi tidak memiliki event ID global.
- Ping konfigurasi yang bertanda tangan dan memiliki `sed` serta `hook_id` diakui tanpa mengubah order.

### Pemeriksaan status

Dokumentasi Digiflazz menyediakan endpoint cek status, tetapi request transaksi juga dapat membuat transaksi baru. Aplikasi sengaja **tidak** memanggil endpoint transaksi sebagai status check. `CanCheckStatus()` bernilai `false`; status akhir diperoleh dari callback resmi. Jika callback terlambat, order tetap nonterminal dan perlu tinjauan operator, bukan dikirim ulang.

## Miracle Gaming

Dokumentasi resmi: <https://docs.miraclegaming.store/>

Dokumentasi provider yang tersedia adalah versi 1.0 tanggal 10 Oktober 2023. Autentikasi memerlukan API key dan whitelist IP server.

### Endpoint yang digunakan

| Method | Path | Fungsi |
|---|---|---|
| POST | `/service` | Daftar layanan |
| POST | `/saldo` | Saldo |
| POST | `/order` | Pembuatan order |
| POST | `/status` | Status berdasarkan invoice provider |

Semua request memakai `Content-Type: application/json` dan `api_key` pada body.

### Payload order

| Field | Sumber |
|---|---|
| `service_id` | SKU supplier produk |
| `target` | Destination order, termasuk format `ID\|Zone` bila produk memerlukannya |
| `idtrx` | Nomor order unik |
| `kontak` | Field pelanggan `phone`, `contact`, `kontak`, `whatsapp`, atau `wa` bila tersedia |
| `callback` | Tidak dikirim karena dokumentasi menandai callback sebagai `SOON` |

Untuk produk Miracle Gaming, admin sebaiknya membuat field produk `phone` atau `kontak` sebagai required agar nomor kontak tersedia pada payload resmi. Dokumentasi `/service` tidak menyediakan stok atau flag unlimited, sehingga adapter tidak mengarang inventory. Produk baru tetap tersembunyi sampai admin mengatur stok/flag unlimited; sync berikutnya mempertahankan inventory yang diatur admin.

### Respons dan status

- Envelope `status:false` selalu menghasilkan error, termasuk saat `data` berupa array kosong.
- Pesan duplicate `idtrx` diperlakukan sebagai error dan attempt dipertahankan; sistem tidak membuat order pengganti.
- Invoice provider disimpan sebagai `SupplierTransactionID`.
- Status `pending` dan `processing` tetap nonterminal.
- Status `success`, `cancel`, `cancelled`, dan `refund` dipetakan ke status internal.
- Respons status dokumentasi dapat memuat `id`, `keterangan`, dan `status` tanpa `idtrx` atau `harga`. Korelasi tetap dilakukan terhadap invoice provider; harga hanya ditolak jika provider mengirim nilai yang berbeda.
- Callback Miracle Gaming tidak diaktifkan karena belum didukung dokumentasi provider.

## QRIS MOUNT STORE (gateway utama)

MOUNT STORE memakai QRIS merchant milik sendiri sebagai payment gateway utama. Admin menempel string QRIS statis (payload EMV) di halaman Metode Pembayaran; aplikasi menyuntikkan nominal dinamis per pesanan (tag 54) dan menghitung ulang CRC — jadi tidak perlu API pihak ketiga.

- Nominal unik: setiap invoice mendapat 3 digit kode unik (mis. Rp50.815) sehingga webhook dapat mencocokkan pembayaran secara otomatis tanpa ambiguitas. Bisa dimatikan dari admin.
- Webhook otomatis: `POST /webhooks/qris` dengan header `X-QRIS-Signature: sha256=<hex HMAC-SHA256 dari body mentah>` memakai secret webhook QRIS (dari admin, fallback APP_SECRET).
- Payload: `{"event":"payment.paid","amount":50815,"reference":"trx-id","timestamp":"RFC3339"}`. Event lain: `payment.expired`, `test.ping`.
- Cocokkan webhook ini di aplikasi pemantau mutasi bank/e-wallet atau forwarder notifikasi yang kamu pakai; begitu nominal unik masuk, pesanan otomatis lunas dan diproses.
- Webhook idempotent (event_id + body hash), signature salah ditolak 401, replay aman.
- Metode pembayaran checkout: QRIS + Saldo MOUNT STORE. Kasera sudah dihapus total dari sistem.

## Pencairan Saldo ke GoPay (hotelmurah.com)

Saldo admin dapat dicairkan ke GoPay lewat hotelmurah.com dari halaman Saldo & Mutasi.

- Daftar nominal diambil live dari endpoint produk e-wallet hotelmurah (GoPay 10.000–100.000).
- Alur: saldo admin dipotong otomatis -> aplikasi membuat order top-up GoPay di hotelmurah -> admin menyelesaikan pembayaran (Midtrans/transfer) -> saldo GoPay terkirim ke nomor tujuan.
- Gagal order = saldo otomatis dikembalikan.
- Kontrol via Rust: `mountctl payout products|list|create <hp> <id-produk>`.
- Cookie sesi hotelmurah (opsional, setting `hotelmurah_session`) membuat order tetap terhubung ke akunmu.

## Urutan aktivasi yang aman

1. Siapkan dokumentasi dan konfigurasi environment tanpa kredensial.
2. Dapatkan kredensial resmi dari pemilik akun dan setujui scope pengujian.
3. Whitelist IP server bila provider memerlukannya.
4. Isi secret melalui environment atau secret manager, bukan source code.
5. Jalankan health check dan katalog tanpa membuat transaksi.
6. Konfigurasi callback HTTPS dan secret yang sama.
7. Verifikasi signature memakai payload uji resmi atau fixture lokal tanpa pembayaran nyata.
8. Baru lakukan satu transaksi nyata setelah persetujuan eksplisit, dengan nominal dan target yang disetujui.
9. Simpan audit trail dan hindari mencetak payload mentah yang mengandung data pelanggan.

## Sumber resmi

- Digiflazz API: <https://developer.digiflazz.com/api/>
- Digiflazz webhook: <https://developer.digiflazz.com/api/buyer/webhook/>
- Miracle Gaming: <https://docs.miraclegaming.store/>
- QRIS standar EMVCo: spesifikasi dynamic QR (tag 54, CRC16)
- hotelmurah.com PPOB: halaman top-up GoPay `https://www.hotelmurah.com/pulsa/top-up-gopay`
