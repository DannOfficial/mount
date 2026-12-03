//go:build mount_noembed

package mountstore

// EmbeddedEnv kosong saat build dengan tag `mount_noembed` (Docker). Runtime
// Docker menerima konfigurasi lewat env_file compose / environment variable,
// sehingga .env tidak perlu ikut ter-embed ke dalam image.
const EmbeddedEnv = ""
