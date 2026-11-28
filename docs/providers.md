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

## Kasera Pay

Dokumentasi resmi: <https://pay.kasera.id/docs/api>

### Endpoint yang digunakan

| Method | Path | Fungsi |
|---|---|---|
| POST | `/transactions` | Membuat payment request |
| GET | `/transactions/:id` | Mengambil status resmi untuk rekonsiliasi |
| GET | `/payment_methods` | Health check konfigurasi |

Autentikasi memakai header `Authorization: Bearer <API key>`. Create payment memakai `Idempotency-Key` yang berasal dari internal order ID.

### Mode

- `PAYMENT_MODE=disabled`: tidak ada panggilan gateway.
- `PAYMENT_MODE=test`: memanggil sandbox resmi Kasera dengan API key `kp_test_`; tidak ada perpindahan uang.
- `PAYMENT_MODE=live`: memanggil API Kasera nyata dengan API key `kp_live_`.

Mode object ditentukan oleh prefix API key, bukan field body. Aplikasi memvalidasi prefix key terhadap `PAYMENT_MODE` dan menyimpan mode yang diharapkan pada payment. Respons create/status diverifikasi terhadap invoice, amount, currency, `external_id`, `merchant_ref`, dan `livemode`. Sandbox test bukan mock internal: QR/VA-nya tidak dapat dibayar sungguhan, hasil diatur melalui mekanisme resmi Kasera, dan webhook tetap ditandatangani.

Untuk pembayaran di atas Rp1.000.000, Kasera mewajibkan description minimal 10 karakter, nama pembeli, email/telepon pembeli, `delivery_date`, dan `delivery_terms_shown=true`. Aplikasi mengisi field tersebut dari data order dan pengguna yang tervalidasi.

### Callback

Endpoint aplikasi: `POST /webhooks/kasera`.

```http
Kasera-Signature-V1: t=<unix>,v1=<hex HMAC-SHA256>
```

Signature dihitung atas:

```text
<timestamp text> + "." + <raw body>
```

Verifier:

- memerlukan tepat satu `t` dan minimal satu `v1`;
- menerima satu atau dua `v1` selama rotasi 24 jam jika salah satu cocok;
- menolak timestamp non-desimal atau di luar toleransi ±300 detik;
- memverifikasi signature sebelum parsing JSON;
- memerlukan `id`, `type`, `livemode`, dan `created_at` yang valid;
- hanya mengambil event ID dari body bertanda tangan, bukan header `Kasera-Event-Id` yang tidak ikut ditandatangani.

Event resmi yang didukung adalah `payment.paid` dan `test.ping`. Payload `payment.paid` tidak memuat `data.status`; jenis event dan `paid_at` yang valid adalah bukti pembayaran. Test ping dicatat tanpa mengubah order. Status expired, failed, atau canceled diperoleh melalui endpoint retrieve saat rekonsiliasi, bukan melalui event webhook yang tidak terdokumentasi.

Korelasi dilakukan terhadap:

- `payment_request_id` dengan invoice tersimpan;
- `external_id` dengan internal order ID;
- `merchant_ref` dengan nomor order;
- amount dan currency;
- `livemode` dengan mode yang disimpan saat order dibuat.

Event paid yang datang setelah status terminal pesanan tetap dapat melunasi pembayaran tanpa menurunkan status terminal pesanan.

### Rekonsiliasi

Worker mengambil status resmi invoice sebelum menerapkan expiry. Rekonsiliasi memakai mode yang tersimpan pada payment, bukan mode environment saat ini. Status create atau redirect frontend tidak pernah menandai pembayaran lunas.

### Refund

Kegagalan supplier membuat record refund `review_required` secara atomik. Eksekusi refund Kasera tidak dihubungkan ke antrean otomatis karena ketersediaan refund bergantung pada metode pembayaran dan kebijakan provider. Admin harus meninjau order dan melakukan refund melalui mekanisme resmi Kasera yang sesuai, lalu mencatat hasilnya. Jangan menganggap record `review_required` sebagai refund yang sudah dikirim.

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
- Kasera API: <https://pay.kasera.id/docs/api>
- Kasera webhook: <https://pay.kasera.id/docs/api/webhook>
- Kasera test mode: <https://pay.kasera.id/docs/api/test-mode>
