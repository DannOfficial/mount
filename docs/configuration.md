# Konfigurasi Environment

Konfigurasi dimuat dari environment proses dan `.env` di working directory. Nilai environment proses memiliki prioritas. String kosong menggunakan default kecuali field yang memang opsional.

## Aplikasi

| Variabel | Default | Keterangan |
|---|---|---|
| `APP_ENV` | `development` | Gunakan `production` untuk mode release. |
| `APP_URL` | `http://localhost:8080` | Origin publik; dipakai same-origin check, return URL, dan OAuth. |
| `APP_SECRET` | kosong | Wajib minimal 32 karakter saat `APP_ENV=production`. Simpan di secret manager. |
| `PORT` | `8080` | Port HTTP backend. |
| `DB_PATH` | `./storage/mount_store.db` | Path SQLite persisten. |
| `TRUST_PROXY` | `false` | Aktifkan hanya bersama daftar CIDR proxy resmi. |
| `TRUSTED_PROXY_CIDRS` | kosong | Daftar CIDR dipisah koma, misalnya `127.0.0.1/32`. Jangan gunakan `0.0.0.0/0` atau `::/0`; batasi ke sumber request reverse proxy. |

## Bootstrap admin

| Variabel | Default | Keterangan |
|---|---|---|
| `ADMIN_EMAIL` | kosong | Jika berisi bersama password dan email belum ada, membuat admin aktif terverifikasi. |
| `ADMIN_PASSWORD` | kosong | Password bootstrap; jangan simpan di repository atau log. |
| `ADMIN_NAME` | `Mount Administrator` | Nama admin bootstrap. |

Bootstrap tidak reset password, tidak mengubah role, dan tidak mengaktifkan akun yang sudah ada. Hapus `ADMIN_PASSWORD` setelah admin dibuat.

## Google OAuth

| Variabel | Default | Keterangan |
|---|---|---|
| `GOOGLE_CLIENT_ID` | kosong | Client ID OAuth resmi. |
| `GOOGLE_CLIENT_SECRET` | kosong | Client secret OAuth resmi. |
| `GOOGLE_REDIRECT_URL` | kosong | Harus sama persis dengan authorized redirect URI, misalnya `http://localhost:8080/auth/google/callback`. |

Login Google memerlukan client ID, client secret, redirect URI, dan setting admin `google_login_enabled=true`. Tombol hanya tampil ketika seluruh syarat terpenuhi. Alur memakai state, nonce, PKCE S256, serta ID token yang diverifikasi dari JWKS Google untuk signature, issuer, audience, kedaluwarsa, dan nonce. Email harus terverifikasi.

Akun dikenali dari `sub` Google, bukan email. Jika email Google bentrok dengan akun lokal, login ditolak; aplikasi tidak melakukan auto-link. Penautan akun eksplisit belum disediakan, sehingga pengguna harus memakai metode login akun yang sudah ada.

## SMTP

| Variabel | Default | Keterangan |
|---|---|---|
| `SMTP_HOST` | `smtp.gmail.com` | Host SMTP. |
| `SMTP_PORT` | `587` | Port STARTTLS. |
| `SMTP_USERNAME` | kosong | Username SMTP. |
| `SMTP_PASSWORD` | kosong | App password atau kredensial SMTP yang sesuai kebijakan akun. |
| `SMTP_FROM_EMAIL` | kosong | Alamat pengirim. |
| `SMTP_FROM_NAME` | `MOUNT STORE` | Nama pengirim. |

SMTP diaktifkan bila username, password, dan from-email terisi. Transport menggunakan STARTTLS; tidak ada opsi plaintext. Password akun Google biasa belum tentu dapat digunakan sebagai SMTP password; ikuti konfigurasi keamanan akun dan kebijakan Google.

## QRIS & Pencairan

String QRIS, secret webhook, dan kode unik nominal dikelola dari halaman admin Metode Pembayaran (database settings), bukan environment.

| Setting admin | Default | Keterangan |
|---|---|---|
| `qris_v2_string` | kosong | Payload EMV QRIS statis merchant; disuntik nominal dinamis otomatis. |
| `qris_webhook_secret` | dari APP_SECRET | Secret HMAC-SHA256 webhook `/webhooks/qris`; bisa diregenerasi dari admin. |
| `qris_unique_amount` | aktif | 3 digit kode unik per invoice untuk pencocokan webhook otomatis. |
| `hotelmurah_session` | kosong | Cookie sesi hotelmurah.com (opsional) untuk pencairan GoPay. |
| `hotelmurah_gopay_type` | 12 | Kode tipe produk e-wallet GoPay di hotelmurah. |

Arti mode:

- `disabled`: QRIS tidak aktif. Order dapat disimpan sebagai `payment_disabled`, tidak pernah ditandai lunas.
- `test`/`live`: hanya menandai mode pada payment (informasi). QRIS diproses lokal tanpa API pihak ketiga.

Jangan mengaktifkan `test` atau `live` tanpa kredensial resmi dan persetujuan. Webhook memerlukan secret dan correlation invoice, order, merchant reference, amount, currency, serta mode yang cocok.

## Digiflazz

| Variabel | Default | Keterangan |
|---|---|---|
| `DIGIFLAZZ_USERNAME` | kosong | Username resmi. |
| `DIGIFLAZZ_API_KEY` | kosong | API key resmi. |
| `DIGIFLAZZ_BASE_URL` | `https://api.digiflazz.com/v1` | Base URL API resmi. |
| `DIGIFLAZZ_WEBHOOK_SECRET` | kosong | Secret yang digunakan provider untuk HMAC callback. |

Adapter menandatangani request daftar harga dan transaksi dengan MD5 sesuai kontrak dokumentasi Digiflazz. Callback diverifikasi dengan HMAC-SHA1. Endpoint transaksi tidak digunakan sebagai pemeriksaan status karena dapat mengulang transaksi.

Sinkronisasi `/price-list` membuat atau memperbarui kategori dan produk publik. Harga jual dihitung dari harga modal ditambah setting `markup_percent`; stok, flag `unlimited_stock`, status ketersediaan, visibilitas, SKU supplier, dan required field `user_id` ikut disinkronkan. Identifier publik memakai hash supplier ID + SKU sehingga SKU internal tidak muncul di kode atau URL. Produk yang sudah dihapus tidak dihidupkan kembali; produk yang hilang dari katalog lengkap dinonaktifkan dalam transaksi yang sama dengan impor. Supplier yang diaktifkan menjalankan sync pertama otomatis, lalu berulang sesuai `SYNC_INTERVAL_MINUTES`. Respons rate-limit berbentuk objek `data` dengan `rc` dan `message` diperlakukan sebagai error, bukan katalog kosong atau data palsu.

## Miracle Gaming

| Variabel | Default | Keterangan |
|---|---|---|
| `MIRACLE_GAMING_API_KEY` | kosong | API key yang dikirim pada body request. |
| `MIRACLE_GAMING_BASE_URL` | kosong | Adapter memakai base URL resmi default bila kosong. |

Tidak ada variabel `MIRACLE_GAMING_SECRET` karena autentikasi yang diimplementasikan adalah API key body. Jangan menambahkan secret palsu. Kontrak `/service` tidak memuat stok; inventory produk Miracle Gaming harus diatur admin dan tidak boleh diganti angka simulasi.

## Cloudflare Turnstile

| Variabel | Default | Keterangan |
|---|---|---|
| `CLOUDFLARE_TURNSTILE_SITE_KEY` | kosong | Site key publik untuk widget. |
| `CLOUDFLARE_TURNSTILE_SECRET_KEY` | kosong | Secret verifikasi backend. |
| `CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME` | `localhost` | Hostname yang harus cocok dengan respons verifikasi; beberapa host lokal dapat dipisahkan koma, misalnya `localhost,127.0.0.1`. |
| Setting `turnstile_required` | `false` | Diubah melalui admin; hanya aktif jika site key dan secret tersedia. |

Token diverifikasi ke endpoint resmi Cloudflare. Widget dan backend memakai action terpisah untuk `login`, `register`, `forgot`, dan `contact`; action yang tidak cocok ditolak. Aplikasi tidak mengklaim WAF, Bot Fight, atau proteksi Cloudflare aktif hanya karena variabel diisi; fitur akun/domain harus dikonfigurasi terpisah.

Pada development, akses GET/HEAD melalui `localhost`, `127.0.0.1`, atau `::1` dinormalisasi ke `APP_URL` ketika `APP_URL` juga loopback. POST dari alias loopback dengan scheme dan port yang sama diterima agar form tidak gagal cross-origin. Pada production, scheme dan host harus tepat sesuai `APP_URL`.

## Worker

| Variabel | Default | Keterangan |
|---|---|---|
| `WORKER_INTERVAL_SECONDS` | `30` | Interval pemrosesan job dan monitoring. |
| `SYNC_INTERVAL_MINUTES` | `60` | Interval sinkronisasi terjadwal. |

Nilai harus positif; nilai tidak valid memakai default. Naikkan interval bila mendekati rate limit provider.

## Pengaturan database

Pengaturan operasional seperti nama toko, konten, branding, maskot, maintenance, registration, password policy, `markup_percent`, batas order, payment instructions, dan rate limit disimpan di SQLite dan dapat diubah admin sesuai kategori.

Secret tidak dapat diedit melalui dashboard. Admin tidak memperoleh akses SQL bebas. Export database memakai allowlist kolom per tabel dan mengecualikan password hash, token, secret, harga modal, dan field internal lain.
