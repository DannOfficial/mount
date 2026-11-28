// Package seed membawa snapshot database MOUNT STORE (katalog produk,
// kategori, metode pembayaran, settings, akun) di dalam binary.
//
// Dipakai saat cold-start di lingkungan serverless (Vercel): filesystem
// hanya bisa ditulis di partisi /tmp dan selalu kosong pada instance baru.
// Tanpa seed, situs akan tampil dengan daftar produk kosong. Dengan seed,
// instance baru menyalin snapshot ini ke /tmp lalu semua halaman etalase
// langsung berfungsi seperti di server utama.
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

// Size returns the byte size of the embedded seed database (0 = belum ada).
func Size() int64 {
        info, err := fs.Stat(files, "mount_store_seed.db")
        if err != nil {
                return 0
        }
        return info.Size()
}

// WriteTo menyalin seed database ke path bila file target belum ada
// (cold start instance serverless). Mengembalikan true bila file baru saja
// ditulis. Penyalinan memakai file sementara + rename agar tidak pernah
// meninggalkan file setengah jadi.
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
