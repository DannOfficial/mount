package seed
import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)
//go:embed mount_store_seed.db
var files embed.FS
func Size() int64 {
	info, err := fs.Stat(files, "mount_store_seed.db")
	if err != nil {
		return 0
	}
	return info.Size()
}
func WriteTo(path string) (bool, error) {
	if path == "" {
		return false, fmt.Errorf("seed: path kosong")
	}
	if Size() == 0 {
		return false, nil
	}
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("seed: cek target: %w", err)
	}
	source, err := files.Open("mount_store_seed.db")
	if err != nil {
		return false, fmt.Errorf("seed: buka embed: %w", err)
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return false, fmt.Errorf("seed: buat folder: %w", err)
	}
	tmp := path + ".seedtmp"
	output, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return false, fmt.Errorf("seed: tulis tmp: %w", err)
	}
	if _, err := io.Copy(output, source); err != nil {
		output.Close()
		_ = os.Remove(tmp)
		return false, fmt.Errorf("seed: salin: %w", err)
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(tmp)
		return false, fmt.Errorf("seed: tutup tmp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return false, fmt.Errorf("seed: rename: %w", err)
	}
	return true, nil
}
// Bytes returns the raw bytes of the embedded seed database. Used to seed a
// remote (libSQL/Turso) database on first boot.
func Bytes() ([]byte, error) {
	return files.ReadFile("mount_store_seed.db")
}
