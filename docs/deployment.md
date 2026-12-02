# Deployment Docker dan Nginx

> **Catatan kompatibilitas:** aplikasi ini bukan Vercel Serverless Function. Entry point menjalankan HTTP server, worker background, bot, dan database SQLite. Filesystem serverless bersifat sementara dan lifecycle function tidak menjamin worker hidup. Jangan gunakan Vercel sebagai deployment produksi untuk konfigurasi ini. Gunakan VPS/container host dengan disk persisten (Docker Compose di bawah). Jangan aktifkan pembayaran live sampai seluruh kredensial resmi tersedia dan diuji.

## Docker Compose (disarankan)

1. Clone repository dan siapkan `.env` dari `.env.example`.
2. Isi `APP_ENV=production`, `APP_URL`, `APP_SECRET` acak minimal 32 karakter, `PORT=8080`, `DB_PATH=/app/storage/mount_store.db`. Simpan kredensial hanya di secret manager/berkas `.env` lokal.
3. Pastikan `PAYMENT_MODE=disabled` sampai pengujian integrasi disetujui.
4. Jalankan:

```bash
cp .env.example .env
# Edit .env dan isi nilai production
docker compose -f compose.yaml up -d --build
docker compose -f compose.yaml logs -f mount-store
```

Compose memetakan backend ke `127.0.0.1:8080` saja dan menyimpan SQLite pada named volume `mount_store_data`. Pasang Nginx/Cloudflare di depan port loopback. Backup volume secara rutin dan uji restore. Jangan hapus volume saat memperbarui image.

Untuk update:

```bash
git pull --ff-only
docker compose -f compose.yaml up -d --build
docker compose -f compose.yaml ps
curl --fail http://127.0.0.1:8080/healthz
curl --fail http://127.0.0.1:8080/readyz
```


## Gambaran

```text
Internet / Cloudflare
        |
      Nginx TLS
        |
  127.0.0.1:8080
        |
  MOUNT STORE (container)
        |
  volume SQLite persisten
```

Backend tidak perlu diekspos langsung ke internet. Nginx menerima body maksimum 1 MiB, membatasi request per IP, menolak path/file sensitif, dan menonaktifkan buffering untuk SSE.

## Build image

```bash
docker build -t mount-store:local .
```

Image build menggunakan Golang Alpine, CGO, `build-base`, dan `sqlite-dev`. Runtime berjalan sebagai user non-root dan hanya memerlukan CA certificate, timezone data, serta volume penyimpanan.

`.dockerignore` mengecualikan `.env`, database, backup, log, binary lokal, dokumentasi, dan test. Secret tidak boleh masuk image layer.

## Menjalankan

Siapkan `.env` di host dengan permission ketat. Minimal production:

```env
APP_ENV=production
APP_URL=https://store.example.com
APP_SECRET=<secret-acak-minimal-32-karakter>
PORT=8080
DB_PATH=/app/storage/mount_store.db
TRUST_PROXY=true
TRUSTED_PROXY_CIDRS=172.17.0.1/32
PAYMENT_MODE=disabled
```

Ganti domain contoh dengan domain aktual. Jalankan:

```bash
docker volume create mount_store_data

docker run -d \
  --name mount-store \
  --init \
  --restart unless-stopped \
  --env-file .env \
  -p 127.0.0.1:8080:8080 \
  -v mount_store_data:/app/storage \
  mount-store:local
```

Port hanya bind ke loopback. Nginx pada host mengakses backend melalui `127.0.0.1:8080`.

Untuk bootstrap admin, tambahkan `ADMIN_EMAIL` dan `ADMIN_PASSWORD` sementara, jalankan sekali, lalu hapus password dari konfigurasi dan recreate container. Bootstrap tidak mereset akun yang sudah ada.

## Nginx

File contoh: [../nginx.conf](../nginx.conf).

1. Salin `nginx.conf` ke direktori konfigurasi Nginx.
2. Ganti `server_name _` dengan domain aktual.
3. Pasang certificate pada `/etc/nginx/tls/fullchain.pem` dan `/etc/nginx/tls/privkey.pem`.
4. Sesuaikan path challenge ACME bila menggunakan Certbot.
5. Uji dan reload:

```bash
nginx -t
systemctl reload nginx
```

Konfigurasi ini mengasumsikan Nginx dan container berjalan pada host yang sama. Bila backend berada di host/container lain, ganti upstream dan batasi akses jaringan.

`TRUST_PROXY=true` harus dipasangkan dengan `TRUSTED_PROXY_CIDRS` yang hanya memuat alamat sumber Nginx. Contoh `172.17.0.1/32` mengasumsikan gateway bridge Docker default; periksa alamat aktual dan ganti bila jaringan berbeda. Untuk proxy host-local/loopback gunakan `127.0.0.1/32` atau `::1/128`. Jangan mempercayai seluruh subnet privat atau `0.0.0.0/0`/`::/0`, dan pastikan port backend tidak dapat diakses langsung dari luar. Dengan konfigurasi ini Gin memakai `X-Forwarded-For` hanya dari proxy tepercaya sehingga rate limit, audit, dan Turnstile memakai IP pengunjung. Nginx contoh tetap membatasi laju dengan `$remote_addr`.

## Health check

```bash
curl --fail http://127.0.0.1:8080/healthz
curl --fail http://127.0.0.1:8080/readyz
```

- Healthcheck container hanya memeriksa proses hidup.
- Readiness menjalankan integrity check SQLite.
- Monitoring production sebaiknya juga memantau job pending/failed, umur job, error webhook, sinkronisasi provider, dan kesehatan disk.

## Backup

Gunakan `/admin/database/backup` untuk backup konsisten dan integrity-checked. Unduh hasil ke storage eksternal yang terenkripsi dan berretensi.

Untuk backup offline:

1. Hentikan container.
2. Backup volume atau seluruh direktori storage.
3. Uji restore pada salinan.
4. Jalankan kembali container.

Jangan hanya menyalin file `.db` yang sedang hidup dan mengabaikan WAL. Jangan menyimpan backup dalam image, static asset, atau direktori yang dapat diakses Nginx.

## Restore

Restore harus melalui Database Manager dengan konfirmasi tambahan. Aplikasi melakukan:

1. Penguncian akses database.
2. Staging file backup.
3. Validasi SQLite dan integrity check.
4. Safety backup database aktif.
5. Aktivasi database baru.
6. Rollback bila aktivasi gagal.

Setelah restore, periksa `/readyz`, login admin, migrasi, order, payment, job, dan audit. Jika rollback gagal, jangan memaksa aplikasi berjalan against database yang tidak terverifikasi; investigasi storage dan fail closed.

## Update

1. Backup dan uji restore.
2. Build image baru.
3. Hentikan container lama.
4. Jalankan image baru dengan volume dan environment yang sama.
5. Periksa log startup, migrasi, health, readiness, dan alur transaksi pada data uji.

Migrasi yang sudah applied tidak boleh diedit. Checksum mismatch akan menghentikan startup. Gunakan satu replica untuk satu file SQLite dan lakukan rolling update hanya dengan satu writer aktif.

## Cloudflare

Aktifkan SSL/TLS, WAF, rate limiting, dan bot protection sesuai paket akun. Untuk webhook, pastikan Cloudflare tidak mengganti body mentah atau menambahkan tantangan yang membuat signature provider tidak cocok. Whitelist endpoint webhook hanya setelah memahami aturan keamanan domain.

Turnstile memerlukan site key, secret key, dan expected hostname yang benar. Mengisi variabel tidak membuktikan WAF atau proteksi Cloudflare aktif.

## Checklist produksi

- [ ] HTTPS dan certificate valid.
- [ ] `APP_URL` sesuai domain publik.
- [ ] `APP_SECRET` kuat dan tidak masuk repository.
- [ ] `PAYMENT_MODE=disabled` sampai kredensial resmi disetujui.
- [ ] Port backend tidak terekspos langsung.
- [ ] Volume SQLite persisten dan dapat dibackup.
- [ ] User container non-root.
- [ ] Log dan secret tidak tercetak.
- [ ] Backup eksternal terjadwal dan restore diuji.
- [ ] SSE berfungsi melalui proxy tanpa buffering.
- [ ] Rate limit dan same-origin diuji melalui domain publik.
- [ ] Tidak ada transaksi live tanpa persetujuan eksplisit.
