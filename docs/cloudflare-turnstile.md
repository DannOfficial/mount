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
6. Isi kedua key langsung dari panel admin: **Admin → Pengaturan → Keamanan, captcha & maintenance** → kolom *Turnstile Site Key* dan *Turnstile Secret Key* → Simpan. Nilai tersimpan di database (persisten di libSQL/Turso) dan langsung aktif tanpa redeploy. Alternatif: environment Vercel `CLOUDFLARE_TURNSTILE_SITE_KEY` / `CLOUDFLARE_TURNSTILE_SECRET_KEY` / `CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME` (perlu redeploy). Panel admin menang bila keduanya diisi.
7. Login sebagai admin → Pengaturan → Keamanan, captcha & maintenance → pilih **Wajib** → Simpan.
8. Tes halaman utama, login, dan daftar. Pastikan callback berhasil dan request tanpa token ditolak.

Aplikasi sengaja tidak menampilkan widget bila salah satu key kosong atau setting admin belum diaktifkan. Ini mencegah tampilan captcha yang tidak mungkin diverifikasi. **Namun bila captcha diset "Wajib" sementara key belum lengkap, verifikasi login sengaja dilewati (fail-open) supaya pengunjung dan admin tidak terkunci keluar** — begitu kedua key terisi, verifikasi langsung dipaksakan.

## Mengaktifkan login Google (OAuth)

Kredensial Google OAuth juga dapat diatur dari panel: **Admin → Pengaturan → Keamanan, captcha & maintenance** → *Google Client ID*, *Google Client Secret*, dan *Google Redirect URI (opsional)*. Alternatif: environment `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REDIRECT_URL`.

- Redirect URI yang terdaftar di Google Cloud Console untuk domain ini: `https://mountstore.my.id/auth/google/callback` (apex). Bila *Google Redirect URI* dibiarkan kosong, aplikasi otomatis memakai `https://<domain-tanpa-www>/auth/google/callback`, sehingga cocok dengan registrasi di atas walau situs dibuka lewat `www.`.
- Tombol "Lanjutkan dengan Google" tampil hanya bila Client ID **dan** Client Secret terisi serta *Login dengan Google* aktif.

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
