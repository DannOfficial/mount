package handler

import (
	"os"
	"path/filepath"
)

// uploadsRoot mengembalikan direktori penyimpanan file upload (bukti
// pembayaran, banner). Pada host serverless (Vercel) direktori project
// bersifat read-only, sehingga upload dialihkan ke partisi /tmp yang
// dapat ditulis. Upload tetap di folder yang sama (storage/uploads)
// saat berjalan di VPS/server biasa.
func uploadsRoot() string {
	if root := os.Getenv("UPLOADS_DIR"); root != "" {
		return root
	}
	if os.Getenv("VERCEL") != "" || os.Getenv("SERVERLESS") == "1" {
		return filepath.Join(os.TempDir(), "mountstore", "uploads")
	}
	return filepath.Join("storage", "uploads")
}
