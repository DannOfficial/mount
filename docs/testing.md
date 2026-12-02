# Pengujian dan Status Verifikasi

Pengujian dibagi menjadi lokal, fixture, browser, dan live provider. Keberhasilan fixture tidak boleh dilaporkan sebagai keberhasilan integrasi live.


## Suite otomatis (dipulihkan 2026-12)

Suite `_test.go` aktif dan dijalankan CI (`.github/workflows/ci.yml`) untuk
paket aplikasi: `go test . ./api ./cmd/... ./internal/... ./migrations ./scripts/... ./web`.

Cakupan saat ini:
- `internal/repository/order_workflow_test.go` — state machine pesanan manual
  (approve/reject/start/complete/cancel), idempotensi, timeline order_events,
  pembatalan pembayaran pending ikut ter-batal.
- `internal/security/validation_test.go` — normalisasi nomor HP Indonesia
  (+62), verifikasi Turnstile: sukses, token ditolak, token kedaluwarsa
  (>5 menit), hostname tidak cocok, token kosong (mock server siteverify).
- `internal/service/hub_test.go` — fan-in SSE multi-topic (regresi: admin
  tidak menerima event topic personal), unsubscribe menghentikan pengiriman.
- `internal/handler/marquee_test.go` — template merender TEPAT SATU bar
  marquee per posisi (regresi bug marquee dobel), app.js memakai modul
  teruji + penanda idempoten, realtime.js membersihkan flash param (regresi
  bug alert dobel).
- `web/static/js/marquee-core.test.js` — (node --test) perhitungan jumlah
  set marquee, lebar grup, durasi, dan jaminan grup >= lebar bar di semua
  breakpoint (360–1920px).
- Paket lain: qrisv2 (CRC + nominal dinamis), hotelmurah, bot (lib/admin/
  commands/plugins).

Jalankan:
```bash
go test . ./api ./cmd/... ./internal/... ./migrations ./scripts/... ./web
go test -race ./internal/service/ ./internal/repository/ ./internal/handler/ ./internal/security/
node --test web/static/js/
```

## Status suite test

Pada 26 November 2026 seluruh file `_test.go` dihapus atas permintaan pemilik proyek. Suite unit/integration dan race detector tidak lagi tersedia; hasil test sebelumnya hanya menjadi catatan historis dan bukan bukti untuk build saat ini.

## Perintah verifikasi saat ini

Prasyarat: Go 1.26+, CGO aktif, dan compiler C. Pada Windows gunakan MinGW-w64 GCC yang tersedia.

```bash
go fmt ./...
go vet ./...
go build ./...
```

Verifikasi runtime dilakukan melalui smoke test server, pemeriksaan SQLite, dan browser test. Fixture provider tidak membuktikan kredensial, IP allowlist, rate limit, akun provider, atau pembayaran sungguhan.

## Status pada 26 November 2026

| Area | Status | Bukti / batas |
|---|---|---|
| Build Go | Terverifikasi | `go build ./...` lulus dengan CGO dan MinGW-w64 GCC |
| Unit dan integration test | Dihapus | Seluruh `_test.go` dihapus atas permintaan; hasil lama hanya historis |
| Static analysis | Terverifikasi | `go vet ./...` lulus |
| Race detector | Tidak tersedia | File test sudah tidak ada |
| Migrasi SQLite | Terverifikasi | Migrasi 0001–0008 diterapkan; `PRAGMA integrity_check` = `ok` dan foreign key check bersih |
| Data uji lokal | Dibersihkan | Akun, session, login history, email job/log, dan record pendukung verifikasi sementara dihapus; katalog, pesanan, broadcast, dan data uji lama tetap bersih |
| Bootstrap admin | Historis terverifikasi | Admin baru dibuat melalui `ADMIN_EMAIL`/`ADMIN_PASSWORD`; akun `admin@mount.local` tidak ada; session verifikasi dihapus |
| Health dan readiness | Terverifikasi lokal | `/healthz` dan `/readyz` merespons 200; database `ok` |
| Katalog realtime | Terverifikasi live read-only | 71 produk dan 11 kategori berasal dari `/price-list` Digiflazz; 67 produk publik; seluruh 71 produk memiliki merek dan tipe supplier; tidak ada transaksi supplier atau pembayaran |
| Homepage dan produk unggulan | Terverifikasi browser/API | Delapan kartu produk nyata tampil melalui fallback katalog saat tidak ada flag unggulan; `/api/v1/bootstrap` mengembalikan data yang sama |
| Katalog dan pagination | Terverifikasi browser | 67 produk publik, 12 kartu per halaman, dan 6 halaman; viewport mobile 327 px tanpa overflow |
| Detail produk dan privasi katalog | Terverifikasi browser/API | Kode dan slug berbasis hash tanpa SKU supplier; harga modal, SKU supplier, ID supplier, dan secret tidak muncul di HTML/API publik |
| Autentikasi UI dan cross-origin | Terverifikasi HTTP/browser | Error form dan middleware HTML memakai halaman UI, API/webhook tetap JSON; origin berbeda ditolak 403 HTML; alias loopback kanonik ke `localhost`; redirect `next` dibatasi path lokal |
| Validasi akun dan sesi | Terverifikasi HTTP | Nomor telepon dinormalisasi ke `+62…`, konfirmasi password, ketentuan, validasi email/password, timestamp persetujuan, pembuatan sesi, login, dan logout diuji dengan akun sementara lalu dihapus |
| Login admin dan customer | Terverifikasi HTTP/browser | Alur login sementara serta safe `next` diuji; isolasi akses, suspensi, reaktivasi, dan revoke session sebelumnya diuji sebelum data uji dibersihkan |
| Checkout dengan produk lokal nyata | Terverifikasi browser historis | Record SQLite lokal dan payment disabled; bukan transaksi provider |
| Impor, ekspor, dan database admin | Terverifikasi browser historis | Dry-run/apply/export produk, filter pesanan, backup SQLite, pencarian tabel, dan ekspor CSV/JSON diuji |
| Admin katalog setelah hardening | Terverifikasi HTTP | Form produk baru memuat `brand` dan `supplier_type`; template impor serta ekspor CSV memuat kedua kolom; sesi admin sementara dihapus |
| Broadcast dan email admin | Terverifikasi browser historis | Draft/delete broadcast, validasi konfirmasi, template email, preview sandbox, dan filter delivery log diuji |
| Profil, keamanan, dan unsubscribe | Terverifikasi browser historis | Preferensi email, password, session, token valid/palsu, dan POST unsubscribe diuji |
| Ikon semut navbar | Terverifikasi browser | Aset `ant-navbar.svg` digunakan pada brand header/footer dan diperiksa pada viewport mobile |
| Artwork pulsa dan game | Terverifikasi browser/API | Seluruh produk XL, Tri, AXIS, Telkomsel, Indosat, Smartfren, by.U, Free Fire, dan Mobile Legends memakai sprite SVG lokal; merek supplier diprioritaskan sehingga “3 GB” pada XL tidak salah menjadi Tri |
| Responsive dan reduced motion | Terverifikasi browser | Screenshot headless homepage desktop 1440 px dan pendaftaran mobile 390 px diperiksa; DOM/computed style 327 px tanpa overflow pada homepage, katalog, detail, dan pendaftaran; animasi utama nonaktif pada reduced motion |
| Google OAuth contract | Historis fixture | State, nonce, PKCE, ID token handler, benturan email, dan setting diuji offline sebelum file test dihapus |
| Google OAuth live | Belum diuji | Memerlukan client OAuth resmi dan persetujuan |
| Turnstile live | Dikonfigurasi lokal, belum diuji | Widget dan backend memakai action terpisah `login`, `register`, `forgot`, dan `contact`; site key nyata menolak localhost dengan error 110200, sehingga `turnstile_required` lokal dikembalikan ke `false` |
| SMTP live | Dikonfigurasi lokal, belum diuji | Kredensial Gmail tersedia di `.env`; tidak ada email uji yang dikirim |
| Digiflazz live | Katalog terverifikasi, transaksi belum | `/price-list` resmi mengembalikan 71 record dan tersimpan ke katalog publik; rate-limit object ditangani sebagai error; whitelist IP dan transaksi belum diuji |
| Miracle Gaming live | Belum diuji | Tidak ada API key/base URL resmi; bypass website tidak dilakukan |
| QRIS live | Dikonfigurasi lokal, teruji E2E | String QRIS asli + secret webhook + aplikasi pemantau mutasi terpasang; nominal unik otomatis |
| Pembayaran dan refund nyata | Belum diuji | Tidak ada transaksi berbayar tanpa persetujuan eksplisit pemilik proyek |
| Docker | Belum dijalankan | Docker tidak tersedia di environment ini |
| Nginx | Belum dijalankan | Nginx tidak tersedia; konfigurasi hanya ditinjau statis |

## Skenario fixture penting

### Pembayaran

- Create invoice tidak menandai payment atau order lunas.
- Redirect frontend tidak diproses sebagai bukti pembayaran.
- Signature webhook QRIS (HMAC-SHA256) diperiksa sebelum JSON.
- Webhook QRIS idempotent (replay aman, event_id + body hash).
- Dua signature `v1` didukung selama rotasi; salah satu harus cocok.
- Saldo bisa dipakai semua pengguna terdaftar; pencairan GoPay tercatat di tabel payouts.
- Event ID hanya berasal dari body bertanda tangan.
- Correlation invoice, order, merchant reference, amount, currency, dan mode harus cocok.
- Event paid yang sama tidak mengirim job fulfilment dua kali.
- Event expired/failed dapat disusul event paid.

### Supplier

- Attempt disimpan sebelum request jaringan.
- Transport error tidak menyebabkan resubmit.
- Status pending/unknown tidak menyebabkan fallback supplier.
- Respons dengan referensi, tujuan, SKU, transaksi, atau harga yang tidak cocok ditolak.
- Digiflazz tidak memakai endpoint transaksi sebagai status check.
- Callback Digiflazz memakai `X-Hub-Signature`, `sn`, dan `rc`.
- Ping Digiflazz bertanda tangan diakui tanpa mengubah order.
- Miracle Gaming mengirim `kontak` bila field pelanggan tersedia dan menolak envelope `status:false`.

### Database dan privasi

- Migrasi yang sudah diterapkan tidak boleh berubah checksum-nya.
- Migrasi gagal melakukan rollback.
- Customer tidak dapat membaca order milik customer lain.
- DTO produk dan order tidak memuat supplier internal atau harga modal.
- Settings bootstrap memakai allowlist, bukan seluruh tabel settings.
- Backup dan restore memeriksa integritas serta mempertahankan kemampuan rollback.

## Pengujian browser lokal

Pengujian browser dilakukan terhadap server lokal `http://localhost:18080` dan database SQLite lokal. Kredensial akun uji tidak disimpan di dokumentasi atau repository. Record uji lokal bukan seed data produksi.

Skenario yang telah diperiksa:

1. Homepage, katalog, detail produk, login admin/customer, checkout produk lokal, dan kondisi payment disabled.
2. Isolasi data customer, suspensi/reaktivasi akun, pergantian password, daftar session, dan revoke session lain.
3. Admin product: impor CSV dry-run tidak menulis data, apply menulis produk, dan ekspor mengikuti filter.
4. Admin orders: pencarian serta filter status, payment status, dan tanggal; URL ekspor mempertahankan filter; tanggal invalid menampilkan satu alert.
5. Broadcast: create draft, preview alur, konfirmasi delete invalid menampilkan error, dan delete dengan `HAPUS` menghapus draft.
6. Settings: penyimpanan menampilkan satu alert sukses dan tidak menyimpan metadata CSRF sebagai setting.
7. Database manager: unduhan backup SQLite memiliki signature dan header attachment yang benar; pencarian tabel dan ekspor CSV/JSON berjalan.
8. Email admin: template invalid mempertahankan draft, template valid menyimpan dan menampilkan sukses, preview sandbox tidak dapat keluar dari iframe, dan filter delivery log diuji.
9. Preferensi promotional email dan token unsubscribe: token palsu ditolak 400, token valid menampilkan konfirmasi, POST menonaktifkan preferensi, lalu preferensi dipulihkan.
10. Pagination customer di luar jangkauan menampilkan halaman valid terakhir dan tautan kembali.
11. Viewport mobile 525 px: homepage, katalog, admin orders/products/settings tidak memiliki overflow horizontal; sidebar berubah menjadi navigasi mobile dan tabel tetap scrollable.
12. Navigasi keyboard menghasilkan `:focus-visible`; reduced motion mematikan animasi marquee dan maskot utama.
13. Console browser tidak memiliki error/warning tak terduga. Respons 400 dari token unsubscribe palsu adalah hasil uji negatif yang diharapkan.
14. Origin berbeda, proteksi file sensitif, dan path internal diperiksa melalui kontrol middleware dan smoke test HTTP.
15. Pendaftaran sementara memeriksa field telepon, konfirmasi password, persetujuan ketentuan, error UI, normalisasi nomor, sesi, safe `next`, dan logout; seluruh record sementara dihapus.
16. Homepage, katalog, detail Free Fire, dan pemetaan artwork XL/Tri/game diperiksa melalui DOM, computed style, API publik, dan console browser.

Batas verifikasi browser:

- Screenshot headless homepage desktop 1440 px dan pendaftaran mobile 390 px telah diperiksa; viewport browser internal tersembunyi, sehingga pemeriksaan tambahan memakai DOM/computed style pada 327 px.
- SSE, detail supplier/payment, serta seluruh halaman error belum diverifikasi browser end-to-end pada sesi ini.
- Docker, Nginx, TLS, SMTP, OAuth live, Turnstile live, supplier live, dan payment live belum dijalankan.

## Pengujian live yang disetujui

Jangan menjalankan skenario live sampai pemilik proyek menyetujui kredensial, mode, target, dan nominal transaksi.

Urutan aman:

1. Isi kredensial melalui environment tanpa mencetaknya.
2. Whitelist IP server dan konfigurasi callback HTTPS.
3. Jalankan health check dan katalog terlebih dahulu.
4. Verifikasi callback dengan mekanisme resmi provider.
5. Lakukan satu transaksi uji yang disetujui.
6. Cocokkan status internal dengan dashboard provider dan simpan audit trail.
7. Uji retry webhook, duplikasi, dan rekonsiliasi tanpa membuat transaksi baru.

## Batas deployment

`Dockerfile` dan `nginx.conf` disediakan sebagai titik awal, tetapi belum dieksekusi di environment ini. Sebelum production, jalankan build image, healthcheck container, uji reverse proxy, TLS, ukuran body, rate limit, dan SSE buffering pada lingkungan deployment yang sebenarnya.
