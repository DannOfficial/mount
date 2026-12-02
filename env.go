package mountstore

import _ "embed"

// EmbeddedEnv berisi template konfigurasi (`.env.example`) dengan nilai
// placeholder — BUKAN kredensial asli. File `.env` asli tidak boleh masuk
// git; konfigurasi produksi diletakkan di environment variable platform
// deploy (Vercel → Settings → Environment Variables) atau file `.env` lokal
// yang di-gitignore. Lihat docs/DEPLOYMENT_ENV.md.
//
//go:embed all:.env.example
var EmbeddedEnv string
