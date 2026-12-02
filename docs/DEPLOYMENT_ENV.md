# Konfigurasi environment & rotasi kredensial (WAJIB DIBACA)

## Kronologi insiden

File `.env` berisi kredensial produksi asli sempat **ter-commit ke repositori
publik** (`github.com/DannOfficial/mount`, publik). Semua kunci di dalamnya
harus dianggap **telah bocor**. File tersebut sudah dihapus dari tracking git
dan ditambahkan ke `.gitignore`; nilai contoh dipindah ke `.env.example`
(tanpa rahasia). Riwayat git lama masih memuat file itu sampai riwayat
ditulis ulang (opsional, lihat bawah).

## AKSI PEMILIK — URUTAN WAJIB

### 1. Set environment variable di Vercel (SEBELUM deploy berikutnya)

Vercel → Project mount → Settings → Environment Variables → tambahkan SEMUA
kunci berikut (Production + Preview). Nilainya = isi `.env` lama Anda.

```
APP_ENV=production
APP_URL=https://www.mountstore.my.id
APP_SECRET=<buat baru, lihat langkah 2>
PORT=3000
DB_PATH=./storage/mount_store.db
ADMIN_EMAIL=<email admin>
ADMIN_PASSWORD=<password baru>
ADMIN_NAME=Administrator
GOOGLE_CLIENT_ID=<client id>
GOOGLE_CLIENT_SECRET=<secret baru dari Google Console>
GOOGLE_REDIRECT_URL=https://mountstore.my.id/auth/google/callback
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=<username smtp>
SMTP_PASSWORD=<app password baru>
SMTP_FROM_EMAIL=<email pengirim>
SMTP_FROM_NAME=MOUNT STORE
DIGIFLAZZ_USERNAME=<username>
DIGIFLAZZ_API_KEY=<api key baru dari Digiflazz>
DIGIFLAZZ_BASE_URL=https://api.digiflazz.com/v1
DIGIFLAZZ_WEBHOOK_SECRET=<secret baru>
MIRACLE_GAMING_API_KEY=
MIRACLE_GAMING_BASE_URL=
PAYMENT_MODE=live
CLOUDFLARE_TURNSTILE_SITE_KEY=<site key>
CLOUDFLARE_TURNSTILE_SECRET_KEY=<secret key>
CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME=www.mountstore.my.id
WORKER_INTERVAL_SECONDS=30
SYNC_INTERVAL_MINUTES=60
BOT_ENABLED=false
BOT_NAME=MOUNT STORE BOT
BOT_PREFIX=!
BOT_TIMEZONE=Asia/Jakarta
BOT_AUTH_MODE=owner
BOT_PHONE_NUMBER=<nomor bot>
BOT_OWNER_NUMBERS=<nomor owner>
BOT_ADMIN_NUMBERS=<nomor admin>
BOT_CURRENCY=IDR
BOT_DB=./storage/bot.db
BOT_WA_DB=./storage/whatsapp.db
BOT_AUTO_RECONNECT=true
BOT_AUTOREAD=false
BOT_DOWNLOADER_ENABLED=false
BOT_MAX_FILE_MB=16
TELEGRAM_BOT_TOKEN=<token @BotFather>
TELEGRAM_OWNER_ID=<chat id owner>
```

> Penting: tanpa langkah ini, deploy Vercel berikutnya berjalan TANPA
> kredensial (APP_ENV=production + APP_SECRET kosong akan menolak boot).
> Deployment yang sedang jalan tetap melayani sampai deploy baru selesai.

### 2. Rotasi SEMUA kredensial yang bocor

| Kredensial | Cara rotasi |
| --- | --- |
| `APP_SECRET` | Generate baru: `python3 -c "import secrets;print(secrets.token_hex(32))"` (semua sesi login pengguna akan keluar — wajar) |
| `ADMIN_PASSWORD` | Ganti dari halaman profil admin setelah login |
| `GOOGLE_CLIENT_SECRET` | Google Cloud Console → Credentials → reset secret |
| `SMTP_PASSWORD` | Buat App Password baru di akun Google, cabut yang lama |
| `DIGIFLAZZ_API_KEY` | Dashboard Digiflazz → regenerate API key |
| `DIGIFLAZZ_WEBHOOK_SECRET` | Admin panel → Metode Pembayaran → QRIS webhook secret → generate ulang |
| Turnstile secret | Cloudflare dashboard → Turnstile → regenerate secret |
| `TELEGRAM_BOT_TOKEN` | @BotFather → /revoke |

### 3. (Opsional, disarankan) Bersihkan riwayat git

Karena repo publik, nilai lama tetap bisa dibaca dari riwayat commit meski
file sudah dihapus. Setelah rotasi (langkah 2), riwayat lama tidak lagi
berbahaya, tetapi Anda bisa membersihkannya:

```bash
pip install git-filter-repo
git clone https://github.com/DannOfficial/mount.git mount-clean
cd mount-clean
git filter-repo --path .env --invert-paths
git push --force origin main   # hati-hati: menulis ulang riwayat
```

## Cara kerja konfigurasi sekarang

Urutan pembacaan (yang pertama menang):
1. Environment variable proses (Vercel dashboard / `export`).
2. File `.env` di disk (lokal, di-gitignore, TIDAK pernah di-commit).
3. `.env.example` ter-embed (nilai placeholder saja — placeholder seperti
   `change-me` otomatis diabaikan, tidak pernah menjadi konfigurasi aktif).

Aturan keras:
- `.env` TIDAK BOLEH di-commit. `.gitignore` sudah memblokirnya.
- Jangan pernah menaruh kredensial asli di `.env.example`, template, atau
  file test.
