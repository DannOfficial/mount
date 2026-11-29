package handler

import (
	"os"
	"path/filepath"
)

func uploadsRoot() string {
	if root := os.Getenv("UPLOADS_DIR"); root != "" {
		return root
	}
	if os.Getenv("VERCEL") != "" || os.Getenv("SERVERLESS") == "1" {
		return filepath.Join(os.TempDir(), "mountstore", "uploads")
	}
	return filepath.Join("storage", "uploads")
}
