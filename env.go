// Package mountstore mengekspos aset build-level untuk aplikasi.
//
// env.go menanamkan berkas .env dari repo ke dalam binary. Di hosting
// serverless (Vercel) berkas .env tidak ikut ter-deploy pada bundel
// lambda, sehingga APP_SECRET/GOOGLE_*/TURNSTILE_* kosong — sesi login
// jatuh terus-menerus dan tombol "Lanjutkan dengan Google" tidak
// pernah muncul. Dengan menanamkan isi .env ke binary (go:embed),
// variabel lingkungan tetap tersedia di serverless TANPA harus diatur
// manual di dashboard Vercel.
//
// Prioritas tetap dijaga: variabel yang sudah ada di environment
// (mis. diatur di Vercel Project Settings) SELALU menang atas nilai
// dari .env yang tertanam. Lihat config.Load.
package mountstore

import _ "embed"

// EmbeddedEnv berisi isi berkas .env pada saat build (kosong bila
// berkas tidak ada, mis. saat repo dikloning tanpa .env).
//
//go:embed all:.env
var EmbeddedEnv string
