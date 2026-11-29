# Deploy MOUNT STORE ke Vercel

Panduan singkat menjalankan MOUNT STORE sebagai fungsi serverless di Vercel
(tanpa error 500 "temporary service is unavailable").

## Kenapa dulu gagal (500)

1. Vercel tidak menjalankan `router.Run()` — project ini hanya punya entry
   server biasa (`cmd/server`). Sekarang ada **`api/index.go`** yang
   mengekspor `Handler(w http.ResponseWriter, r *http.Request)`. Rewrite
   catch-all di **`vercel.json`** meneruskan path asli sebagai query
   `__mount_path`; handler memulihkan path tersebut sebelum Gin melakukan
   pencocokan route. Rewrite root ditulis terpisah agar `/` juga cocok.
2. Filesystem Vercel read-only kecuali `/tmp`. Database dan folder upload
   kini otomatis dialihkan ke `/tmp/mountstore/...` saat `VERCEL=1`.
3. Driver SQLite lama (mattn/go-sqlite3) butuh CGO — build serverless
   mengizinkan CGO. Sudah diganti driver **pure-Go** (glebarez/sqlite),
   jadi binary yang sama jalan di VPS maupun Vercel.
4. Katalog kosong saat cold start: instance serverless selalu mulai dari
   `/tmp` kosong. Sekarang binary membawa **seed katalog** (snapshot produk,
   kategori, metode pembayaran, settings, akun) yang disalin otomatis saat
   cold start.
5. Bot WhatsApp tidak dijalankan di serverless (butuh proses hidup terus +
   file sesi). Bot tetap jalan di server/VPS seperti biasa.

## Langkah deploy

1. Push project ini ke repo GitHub (private), lalu di Vercel:
   **Add New Project → Import Git Repository**.
   Vercel membaca versi Go dari `go.mod` — tidak perlu build command.
2. Set Environment Variables (Settings → Environment Variables), minimal:

   | Variabel | Nilai |
   |---|---|
   | `APP_ENV` | `production` |
   | `APP_SECRET` | string acak min. 32 karakter |
   | `APP_URL` | `https://<domain-vercel-anda>` |
   | `ADMIN_EMAIL` | `danigtps@gmail.com,admin@mountstore.id` |
   | `ADMIN_PASSWORD` | password admin bootstrap |
   | `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` / `GOOGLE_REDIRECT_URL` | dari Google Cloud Console (redirect: `https://<domain>/auth/google/callback`) |
   | `SMTP_USERNAME` / `SMTP_PASSWORD` / `SMTP_FROM_EMAIL` | kirim email |
   | `DIGIFLAZZ_USERNAME` / `DIGIFLAZZ_API_KEY` | supplier produk |
   | `PAYMENT_MODE` + `KASERA_API_KEY` | `live` + `kp_live_...` |
   | `CLOUDFLARE_TURNSTILE_SITE_KEY` / `CLOUDFLARE_TURNSTILE_SECRET_KEY` | anti-bot |

   Tidak perlu `DB_PATH` — otomatis `/tmp/mountstore/mount_store.db`.
3. Deploy. Setiap request HTTP masuk lewat `api/index` (maxDuration 60s).

## Membatasi & catatan penting

- **Data bersifat per-instance**: order/login baru di Vercel tersimpan di
  `/tmp` instance itu saja dan hilang saat instance didaur ulang. Untuk
  produksi penuh (order nyata, bot WA, sync otomatis), gunakan server/VPS —
  Vercel cocok untuk etalase/demo/backup publik.
- **Sync supplier otomatis dimatikan** di serverless supaya banyak instance
  tidak memanggil API supplier bersamaan (memicu 429). Sync manual tetap
  bisa dari admin panel.
- **Menyegarkan seed**: setelah katalog berubah di server utama, jalankan
  `go run ./scripts/make_seed` lalu commit `internal/seed/mount_store_seed.db`
  — deploy berikutnya membawa katalog terbaru.
- Fitur yang butuh Chrome headless (cek username game tertentu) hanya aktif
  di server yang punya Chrome.

## Struktur file terkait

```
api/index.go        entry serverless (Handler) — dipakai Vercel
vercel.json         routing semua request → api/index
internal/seed/      snapshot database ter-embed (go:embed)
scripts/make_seed/  generator seed dari database utama
cmd/server/         entry server biasa (VPS) — TIDAK berubah
```

## Redeploy note

A redeploy was triggered on 2026-11-30 after the route-rewrite contract (vercel.json + api/index.go) landed, to ensure production serves the latest build.
