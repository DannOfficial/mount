# Referensi API

Base path versi 1: `/api/v1`. API publik dan API pelanggan menggunakan cookie session yang sama dengan halaman web.

## Autentikasi dan CSRF

- Login email/password: `POST /login` dengan form `email`, `password`, dan `next` opsional. Registrasi memakai `POST /register` dengan nama, email, nomor telepon, password, konfirmasi, persetujuan terms, serta token Turnstile bila diaktifkan.
- Cookie: `mount_session`, opaque token, HttpOnly, SameSite=Lax, Secure pada production.
- Token hanya disimpan sebagai SHA-256 hash di database.
- Endpoint customer/admin memerlukan cookie sesi aktif dan akun `active`.
- Mutasi memerlukan `X-CSRF-Token` atau form `_csrf` yang cocok dengan session.
- Request mutasi lintas origin ditolak bila `Origin` atau `Referer` tidak cocok dengan `APP_URL`.
- Response customer/admin menggunakan `Cache-Control: no-store`.

API ini bukan API bearer publik. Jangan mengirim API key supplier/payment sebagai autentikasi pelanggan.

## Health

### `GET /healthz`

Menunjukkan proses HTTP hidup.

```json
{"status":"ok","service":"mount-store","time":"2026-11-25T00:00:00Z"}
```

### `GET /readyz`

Menjalankan `PRAGMA integrity_check`. Mengembalikan 200 jika hasilnya `ok`, selain itu 503. Field worker menunjukkan komponen worker tersedia, bukan probe liveness worker terpisah.

## Endpoint publik

| Method | Path | Fungsi |
|---|---|---|
| GET | `/api/v1/bootstrap` | Setting publik, featured products, kategori, server time |
| GET | `/api/v1/products` | Katalog produk aktif dengan pagination |
| GET | `/api/v1/products/:slug` | Detail produk aktif |
| GET | `/api/v1/categories` | Kategori aktif |

### Query katalog

`GET /api/v1/products?page=1&q=github&category=<id>&sort=popular`

- `page`: integer positif, default 1.
- `q`: pencarian nama, deskripsi, atau kode produk.
- `category`: category ID.
- `sort`: `price_asc`, `price_desc`, `popular`; default featured/terbaru.
- Default 24 item per halaman.

Contoh response:

```json
{
  "data": [
    {
      "id": "product-id",
      "code": "PUBLIC-CODE",
      "name": "Nama Produk",
      "slug": "nama-produk",
      "category_id": "category-id",
      "category_name": "Kategori",
      "selling_price": 50000,
      "stock": 10,
      "unlimited_stock": false,
      "required_fields": "[]"
    }
  ],
  "total": 1,
  "page": 1
}
```

DTO produk publik menyertakan `brand`, `supplier_type`, dan metadata artwork (`artwork_icon`, `artwork_kind`, `artwork_label`) untuk ikon pulsa/game. DTO tidak memuat harga modal, supplier ID, supplier SKU, atau supplier name.

## Endpoint pelanggan

Memerlukan session aktif.

| Method | Path | Fungsi |
|---|---|---|
| GET | `/api/v1/me` | Profil pengguna saat ini |
| GET | `/api/v1/orders?status=processing` | Maksimal 50 order milik pengguna |
| GET | `/api/v1/notifications` | Maksimal 50 notifikasi milik pengguna |
| GET | `/api/v1/events` | SSE notifikasi realtime |

### `GET /api/v1/me`

Mengembalikan `{"data": {...}}` tanpa password hash atau Google ID. Field profil meliputi ID, nama, email, role, status, verifikasi email, avatar, waktu login, created, dan updated.

### `GET /api/v1/orders`

Filter `status` opsional. Response:

```json
{
  "data": [
    {
      "id": "order-id",
      "order_number": "MS-20261125-ABCD1234",
      "user_id": "current-user-id",
      "product_id": "product-id",
      "product_name": "Nama Produk",
      "product_slug": "nama-produk",
      "quantity": 1,
      "unit_price": 50000,
      "total": 50000,
      "status": "processing",
      "payment_status": "paid",
      "customer_data": "{\"user_id\":\"12345\"}",
      "destination": "12345",
      "created_at": "2026-11-25T00:00:00Z"
    }
  ],
  "total": 1
}
```

Order selalu difilter `user_id` session. DTO tidak memuat assigned supplier, attempt, supplier reference, provider transaction ID, idempotency key, version, failure reason mentah, atau next-check internal.

### `GET /api/v1/events`

Content-Type `text/event-stream`.

Event awal:

```text
event: connected
data: {"status":"connected"}

```

Notifikasi baru:

```text
event: update
data: {...notification...}

```

Heartbeat dikirim sebagai komentar SSE setiap 25 detik. Koneksi diputus saat request context selesai. Proxy harus menonaktifkan buffering SSE.

## Halaman dan aksi berbasis form

REST JSON tidak mencakup seluruh dashboard. Aksi berikut memakai form HTML, session, CSRF, dan redirect:

- Checkout: `POST /checkout`.
- Retry/pemeriksaan invoice: `POST /orders/:id/pay`.
- Logout: `POST /logout`.
- Profil: `POST /profile`.
- Password: `POST /security/password`.
- Revoke session: `POST /security/sessions/:id/revoke`.
- Notifikasi: `POST /notifications/:id/read`, `POST /notifications/read-all`.
- Seluruh aksi admin `/admin/*`.

Customer order detail selalu memuat filter kepemilikan. Admin memerlukan role `admin`.

## Webhook provider

Endpoint ini tidak memakai session atau CSRF pelanggan.

| Method | Path | Header verifikasi |
|---|---|---|
| POST | `/webhooks/qris` | `X-QRIS-Signature: sha256=<hex HMAC-SHA256>` |
| POST | `/webhooks/digiflazz` | `X-Hub-Signature` (`sha1=<HMAC-SHA1 hex>`) |

Body maksimum 1 MiB. Response sukses `{"received":true}`. Error bersifat generik:

- 401: signature tidak valid.
- 400: payload tidak valid.
- 409: konflik event atau correlation pembayaran.
- 503: konfigurasi, pemrosesan, atau penyimpanan gagal.

Event yang sama dengan body sama dan sudah processed diakui tanpa apply ulang. Body berbeda untuk identitas event sama menghasilkan konflik. Event gagal dapat dicoba ulang dengan body yang sama.

## Error dan pagination

Error JSON umumnya memakai `{"error":"pesan"}`. Kegagalan middleware pada halaman HTML menampilkan halaman error UI; GET yang memerlukan login dialihkan ke `/login?next=...`, sedangkan `/api/*` dan `/webhooks/*` tetap mengembalikan JSON. Jangan mengandalkan pesan error mentah sebagai kontrak stabil. Pagination katalog memakai `page`; order API pelanggan saat ini dibatasi 50 item terbaru dan menyediakan `total`.
