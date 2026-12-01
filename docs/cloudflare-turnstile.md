# Cloudflare Challenge dan Turnstile

MountStore mendukung **Cloudflare Turnstile** sebagai widget verifikasi di halaman utama, login, dan daftar. Verifikasi token dilakukan oleh backend ke endpoint Siteverify Cloudflare; bukan sekadar pemeriksaan JavaScript.

## Perbedaan dua tampilan

- **Turnstile widget**: komponen yang ditanam di dalam halaman MountStore. Mode Managed dapat menampilkan interaksi sesuai penilaian Cloudflare.
- **Cloudflare Managed Challenge**: halaman interstitial penuh seperti layar “Performing security verification / Just a moment…” pada screenshot. Halaman ini disajikan oleh jaringan Cloudflare sebelum request mencapai Vercel, bukan dirender oleh template MountStore.

Keduanya dapat digunakan bersamaan, tetapi pengaturan salah satunya tidak otomatis mengaktifkan yang lain. Jangan membuat halaman tiruan yang menyatakan pengunjung lolos tanpa token yang diverifikasi server.

## Mengaktifkan widget Turnstile

1. Buka Cloudflare Dashboard → Turnstile → Add widget.
2. Beri nama, misalnya `MOUNT STORE — mountstore.my.id`.
3. Pilih widget mode **Managed**.
4. Daftarkan hostname publik yang benar-benar dipakai, misalnya `mountstore.my.id` dan/atau `www.mountstore.my.id`. Tambahkan domain lain hanya jika memang mengarah ke aplikasi yang sama.
5. Salin **Site Key** dan **Secret Key**.
6. Di Vercel → Project → Settings → Environment Variables, isi:
   - `CLOUDFLARE_TURNSTILE_SITE_KEY` = Site Key (boleh tampil di HTML).
   - `CLOUDFLARE_TURNSTILE_SECRET_KEY` = Secret Key (server-side only, jangan pernah masukkan ke frontend atau repository).
   - `CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME` = hostname aplikasi, dipisah koma bila lebih dari satu.
7. Terapkan pada environment Production (dan Preview hanya jika hostname preview terdaftar di widget).
8. Redeploy Vercel.
9. Login sebagai admin → Pengaturan → Keamanan, captcha & maintenance → pilih **Wajib** → Simpan Konfigurasi.
10. Tes halaman utama, login, dan daftar. Pastikan callback berhasil dan request tanpa token ditolak.

Aplikasi sengaja tidak menampilkan widget bila salah satu key kosong atau setting admin belum diaktifkan. Ini mencegah tampilan captcha yang tidak mungkin diverifikasi.

## Mengaktifkan halaman interstitial penuh

Untuk halaman seperti screenshot, gunakan Cloudflare Dashboard pada zone domain:
1. Pastikan DNS record aplikasi berstatus **Proxied** (awan oranye), bukan DNS only.
2. Buka **Security → WAF → Custom rules** (nama menu dapat berubah).
3. Buat rule dengan scope yang sesuai; jangan langsung menantang webhook pembayaran, callback supplier, endpoint API yang dipakai server, atau asset statis.
4. Pilih action **Managed Challenge** untuk request yang memang ingin diperiksa. Uji dulu pada path publik biasa dan periksa Security Events sebelum memperluas cakupan.
5. Jangan mengaktifkan Under Attack Mode untuk semua trafik secara permanen tanpa menguji dampaknya terhadap checkout, webhook QRIS/Digiflazz, API, dan integrasi server-to-server.

Managed Challenge adalah fitur Cloudflare edge dan tidak dapat diaktifkan hanya dengan mengubah source code atau setting admin MountStore. Untuk menghindari loop challenge, jangan menantang request webhook QRIS/Digiflazz atau endpoint yang perlu dipanggil otomatis oleh provider.

## Troubleshooting

- Widget tidak muncul: cek Site Key, Secret Key, hostname allowlist, setting `turnstile_required`, lalu redeploy setelah perubahan environment.
- Hostname mismatch: pastikan `CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME` cocok dengan hostname yang diverifikasi, tanpa skema atau path.
- Widget terus gagal: cek browser console, CSP, pemblokir script, dan Security Events Cloudflare.
- Jangan membagikan Secret Key di chat, screenshot, frontend, atau commit Git.
