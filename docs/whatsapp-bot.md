# Bot WhatsApp Terintegrasi — MOUNT STORE

Bot WhatsApp (mount-bot) kini berjalan **di dalam server MOUNT STORE** sebagai
satu proses. Nomor admin WhatsApp bisa melihat produk, mengatur produk, memantau
order, dan menerima notifikasi pembayaran langsung dari WhatsApp.

## Cara mengaktifkan

1. Isi `BOT_PHONE_NUMBER` di `.env` dengan nomor WhatsApp yang akan dijadikan
   bot (format internasional tanpa `+`, contoh `6281234567890`).
2. Restart server (dev.sh otomatis restart).
3. Buka **Admin Panel → Bot WhatsApp** (`/admin/bot`): kode pairing muncul di
   halaman itu. Buka WhatsApp di HP → *Perangkat tertaut* → *Tautkan perangkat*
   → *Tautkan dengan nomor telepon* → masukkan kode.
4. Setelah tertaut, status berubah **Terhubung** dan bot siap dipakai.
5. Tambahkan nomor admin (penerima notifikasi + akses perintah admin) di
   **Admin Panel → Bot WhatsApp → Pengaturan bot**.

Alternatif mode `BOT_AUTH_MODE=qr` menampilkan QR (kode QR tersimpan juga di
halaman admin) untuk discan dari HP.

## Perintah bot (store)

Prefix: `.` `!` `/` `?` `$` `%` `&` `#`

| Perintah | Akses | Fungsi |
| --- | --- | --- |
| `.produk [kata kunci] [halaman]` | publik | Cari produk MOUNT STORE |
| `.item <ref>` | publik | Detail produk (slug/kode) |
| `.kategori` | publik | Daftar kategori |
| `.beli <ref>` | publik | Tautan checkout web |
| `.statistik` | admin | Statistik penjualan (order hari ini, pendapatan, dll) |
| `.stok [ambang]` | admin | Produk dengan stok menipis |
| `.setstok <ref> <jumlah>` | admin | Ubah stok produk |
| `.setharga <ref> <harga>` | admin | Ubah harga jual produk |
| `.produkon / .produkoff <ref>` | admin | Tampilkan/sembunyikan produk |
| `.order [status] [n]` | admin | Order terbaru (pending/lunas/selesai/gagal) |
| `.invoice <nomor>` | admin | Detail satu order |
| `.konfirmasi <nomor>` | admin | Tandai order LUNAS → otomatis proses supplier |
| `.cancelorder <nomor>` | admin | Batalkan order yang belum lunas |
| `.selesaikan <nomor>` | admin | Tandai pesanan joki selesai |
| `.menu` | publik | Semua perintah bot |

Perintah admin divalidasi per nomor WhatsApp: daftar nomor di `/admin/bot`,
variabel `BOT_OWNER_NUMBERS`/`BOT_ADMIN_NUMBERS` di `.env`, atau owner bot.

## Notifikasi otomatis (WhatsApp)

Dikirim ke semua nomor admin (dan ke pembeli bila order mencantumkan nomor
WhatsApp):

- `PESANAN BARU` — order dibuat, menunggu pembayaran
- `PEMBAYARAN BERHASIL` — pembayaran terverifikasi (webhook Kasera / konfirmasi manual / bot)
- `PESANAN DIPROSES` — pesanan joki masuk antrean
- `PESANAN SELESAI` — pesanan selesai
- `PESANAN GAGAL` — pesanan gagal / dikembalikan
- `PESANAN DIBATALKAN` — order dibatalkan
- `TOP UP SALDO BERHASIL` — top up saldo berhasil

Notifikasi bisa dimatikan dari **Admin Panel → Bot WhatsApp** tanpa restart.

## Konfigurasi `.env`

```
BOT_ENABLED=true
BOT_NAME=Mount Store
BOT_PREFIX=^[./!#$%&?]
BOT_TIMEZONE=Asia/Jakarta
BOT_AUTH_MODE=pairing        # qr | pairing
BOT_PHONE_NUMBER=            # nomor bot (wajib untuk pairing)
BOT_OWNER_NUMBERS=           # nomor owner, dipisah koma
BOT_ADMIN_NUMBERS=           # nomor admin tambahan, dipisah koma
BOT_DB=storage/bot.db
BOT_WA_DB=storage/whatsapp.db
```

## Arsitektur

- `internal/bot/` — seluruh bot (core, commands, plugins, database, lib) di dalam
  modul server.
- `internal/bot/bridge/` — jembatan bot ↔ database `mount_store.db`: query
  produk/order/statistik, pengiriman notifikasi, aksi order (dipinjam dari
  service commerce agar logika bisnis tidak dibypass).
- `internal/bot/plugins/mountstore.go` — perintah store di atas bridge.
- `internal/handler/admin_bot.go` + `web/templates/admin/bot.html` — halaman
  admin status/konfigurasi bot.
- Server web tetap berjalan walau koneksi WhatsApp gagal; bot mencoba ulang
  otomatis (backoff 15 detik → 2 menit).
