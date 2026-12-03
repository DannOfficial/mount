//go:build !mount_noembed

package mountstore

import _ "embed"

// EmbeddedEnv berisi salinan .env repositori saat build. Dipakai sebagai
// fallback TERAKHIR setelah environment variable proses dan .env di disk,
// sehingga deployment serverless (Vercel) yang tidak punya file .env runtime
// tetap mendapat konfigurasi pemilik. Build Docker memakai tag
// `mount_noembed` (env_stub.go) karena compose menyuntikkan env runtime.
//
//go:embed all:.env
var EmbeddedEnv string
