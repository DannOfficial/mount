# Cloudflare: Managed Challenge (edge) + Turnstile (aplikasi)

MOUNT STORE memakai Cloudflare pada DUA lapisan yang BERBEDA dan tidak
saling menggantikan:

| Lapisan | Fitur | Dikelola di | Status |
| --- | --- | --- | --- |
| Edge (jaringan Cloudflare) | **Managed Challenge** asli (interstitial "Just a moment...", Ray ID asli, cookie `cf_clearance`) | Dashboard Cloudflare → Security → WAF | **PERLU AKSI PEMILIK DOMAIN** (lihat bawah) |
| Aplikasi (server MOUNT STORE) | **Turnstile** widget asli (form login/register/contact + gerbang situs `/cf`) | Admin panel → Pengaturan (`turnstile_required` + site key/secret) | Sudah berjalan |

## 1. Managed Challenge asli (edge) — langkah pemilik domain

> Halaman interstitial Cloudflare yang asli TIDAK dapat dan TIDAK boleh
> direplikasi oleh aplikasi. Aplikasi lama sempat meniru optik halaman
> tersebut (Ray ID acak, parameter `__cf_chl_rt_tk` palsu) — perilaku itu
> sudah dihapus dan diganti halaman verifikasi jujur ber-branding MOUNT
> STORE di `/cf` dengan widget Turnstile asli.

Prasyarat: domain `mountstore.my.id` sudah di-proxy Cloudflare (oranye).
Verifikasi: `curl -I https://www.mountstore.my.id` harus menampilkan header
`server: cloudflare` (saat ini traffic sudah melewati Cloudflare).

Langkah di dashboard Cloudflare (akses pemilik):

1. **Security → WAF → Custom rules → Create rule**
   - Rule name: `Challenge sensitive pages`
   - Field: `URI Path`, Operator: `equals`, Value salah satu dari:
     `/login`, `/register`, `/forgot-password`, `/reset-password`, `/contact`
   - And (add field): `Request Method` `equals` `POST`
     *(GET halaman tidak ditantang agar browsing tetap mulus; submit form yang ditantang)*
   - Action: **Managed Challenge**
2. **Security → WAF → Custom rules → Create rule** (aturan kedua)
   - Rule name: `Challenge aggressive browsing`
   - Expression (Edit expression):
     `(http.request.uri.path contains "/checkout" and http.request.uri.path contains "/pay") or (http.user_agent contains "curl") or (http.user_agent contains "wget")`
   - Action: **Managed Challenge**
   - Catatan: sesuaikan dengan toleransi false-positive; pantau Security → Events.
3. **JANGAN tantangkan** path berikut (aturan Skip / atau cukup jangan buat
   aturan untuk mereka):
   - `/webhooks/*` — callback pembayaran & supplier (server-ke-server, akan
     GAGAL bila ditantang). Untuk memastikan, buat aturan ketiga:
     Field `URI Path` `starts with` `/webhooks/` → Action: **Skip** (jika
     memakai Ruleset) atau cukup pastikan tidak ada aturan challenge yang
     cocok.
   - `/static/*`, `/media/*` — aset publik.
   - `/api/v1/system/control`, `/healthz`, `/readyz` — monitoring.
   - `/webhooks/digiflazz` khususnya memakai verifikasi signature HMAC di
     level aplikasi — sudah aman tanpa challenge.
4. **Security → Bots** → aktifkan *Bot Fight Mode* (opsional, ringan).
5. **SSL/TLS** → mode *Full (strict)* (origin Vercel sudah HTTPS).

### Mencegah tantangan ganda / loop

Aplikasi mendeteksi cookie `cf_clearance` (dipasang Cloudflare setelah
pengunjung lolos Managed Challenge edge). Bila cookie itu ada, gerbang
aplikasi `/cf` otomatis dilewati — pengunjung tidak ditantang dua kali.
Bila edge challenge aktif, admin boleh mematikan `turnstile_required` di
Pengaturan untuk halaman publik (form login tetap terlindungi Turnstile
terpisah).

## 2. Turnstile (aplikasi) — sudah aktif

- Widget asli dari `challenges.cloudflare.com/turnstile` (bukan tiruan).
- Verifikasi server-side `siteverify` dengan validasi: token sukses,
  hostname cocok (`CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME`), action cocok,
  dan `challenge_ts` segar (maks 5 menit) — token kedaluwarsa/replay ditolak.
- Token kosong / gagal verifikasi TIDAK PERNAH dianggap valid.
- Konfigurasi: `.env` → `CLOUDFLARE_TURNSTILE_SITE_KEY`,
  `CLOUDFLARE_TURNSTILE_SECRET_KEY`, `CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME`.

## 3. Ringkasan status jujur

- [x] Turnstile widget + siteverify server-side: **aktif & teruji** (unit
  test menolak token kedaluwarsa/hostname salah/token kosong).
- [x] Tiruan halaman Cloudflare: **sudah dihapus** dari aplikasi.
- [x] Deteksi `cf_clearance` (anti tantangan ganda): **aktif**.
- [ ] Managed Challenge edge: **menunggu konfigurasi pemilik** di dashboard
  Cloudflare sesuai langkah di atas. Aplikasi TIDAK dapat mengaktifkannya
  sendiri.


## Investigasi parameter `?cf=...` (referensi tikwm.com)

Pertanyaan: apakah parameter `?cf=...` pada URL challenge (mis. `https://tikwm.com/?cf=...`)
dihasilkan oleh Cloudflare?

**Kesimpulan investigasi (basis: perilaku resmi Cloudflare Turnstile/Managed Challenge):**

1. Halaman **Managed Challenge** Cloudflare bekerja sebagai interstitial di edge:
   browser menerima halaman challenge pada URL yang SAMA dengan yang diminta;
   token internal (`__cf_chl_tk`, `__cf_chl_rt_tk`) diselipkan sebagai *hidden form
   fields* pada POST internal challenge, **bukan** sebagai query string `?cf=...`
   yang terlihat. Cookie hasilnya adalah `cf_clearance` (JWT terverifikasi edge).
2. Dengan demikian, `?cf=...` pada tikwm.com **bukan parameter standar Cloudflare**.
   Pola paling mungkin: parameter milik aplikasi/situs itu sendiri — mis. redirect
   internal setelah challenge selesai (cache-buster/penanda "baru lolos challenge")
   atau flag routing aplikasi. Cloudflare tidak mendokumentasikan `?cf=` sebagai
   bagian dari Managed Challenge, dan tidak ada switch konfigurasi yang
   menghasilkan query string tersebut.
3. Karena itu MOUNT STORE **tidak** meniru/meng-hardcode `/?cf=...`. Menambahkan
   parameter palsu tidak menambah keamanan apa pun dan melanggar prinsip
   "verification dilakukan oleh Cloudflare, bukan frontend".

**Padanan legitim yang diimplementasikan di aplikasi ini:**

- Gate aplikasi `GET /cf?next=<uri>` (Turnstile asli, server-side verify) —
  URL challenge internal memakai `next=...`, bukan `cf=...`, karena itulah yang
  dibutuhkan arsitektur kita (redirect kembali ke halaman asal setelah lolos).
- Deteksi cookie `cf_clearance`: pengunjung yang sudah lolos **Managed Challenge
  edge asli** langsung dilewati tanpa challenge kedua (anti challenge loop).
- Managed Challenge edge untuk seluruh domain/endpoint sensitif tetap
  dikonfigurasi pemilik domain di dashboard Cloudflare (lihat checklist di atas).
