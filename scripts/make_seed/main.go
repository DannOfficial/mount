// Command make_seed membuat snapshot database MOUNT STORE untuk disematkan
// (go:embed) ke binary serverless (Vercel).
//
// Cara kerja:
//  1. Buka database utama (read-only) lalu VACUUM INTO snapshot — snapshot
//     konsisten walaupun server sedang berjalan (aman untuk WAL).
//  2. Hapus tabel operasional (order, notifikasi, job, dsb.) dari snapshot —
//     instance serverless memulai dari kondisi bersih.
//  3. VACUUM ulang supaya file kecil, lalu tulis ke
//     internal/seed/mount_store_seed.db.
//
// Pemakaian:  go run ./scripts/make_seed
// Sumber DB:  env DB_SRC (default ./storage/mount_store.db)
package main

import (
        "database/sql"
        "encoding/json"
        "fmt"
        "log"
        "os"
        "path/filepath"

        _ "github.com/glebarez/go-sqlite"
)

const (
        defaultSource = "./storage/mount_store.db"
        outputPath    = "internal/seed/mount_store_seed.db"
)

// VOLATILE berisi tabel yang isinya spesifik per-instance (transaksi,
// antrean, log) sehingga dibersihkan dari seed. Tabel referensi — produk,
// kategori, users, payment methods, settings, banners — tetap dipertahankan
// supaya situs di Vercel langsung hidup penuh.
var VOLATILE = []string{
        "orders",
        "order_items",
        "payments",
        "transactions",
        "notifications",
        "background_jobs",
        "broadcasts",
        "broadcast_logs",
        "broadcast_deliveries",
        "email_deliveries",
        "email_tokens",
        "audit_logs",
        "system_logs",
        "sessions",
        "password_resets",
        "guest_orders",
        "wallet_transactions",
        "jobs",
}

func main() {
        source := os.Getenv("DB_SRC")
        if source == "" {
                source = defaultSource
        }
        if _, err := os.Stat(source); err != nil {
                log.Fatalf("database sumber tidak ditemukan: %v", err)
        }

        tmpDir, err := os.MkdirTemp("", "mountstore-seed-*")
        if err != nil {
                log.Fatal(err)
        }
        defer os.RemoveAll(tmpDir)
        snapshot := filepath.Join(tmpDir, "snapshot.db")

        src, err := sql.Open("sqlite", "file:"+filepath.ToSlash(source)+"?mode=ro")
        if err != nil {
                log.Fatal(err)
        }
        if _, err := src.Exec("VACUUM INTO ?", snapshot); err != nil {
                src.Close()
                log.Fatalf("VACUUM INTO gagal: %v", err)
        }
        src.Close()

        work, err := sql.Open("sqlite", snapshot+"?_pragma=journal_mode(DELETE)&_pragma=busy_timeout(5000)")
        if err != nil {
                log.Fatal(err)
        }
        defer work.Close()

        rows, err := work.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
        if err != nil {
                log.Fatal(err)
        }
        var tables []string
        for rows.Next() {
                var name string
                if err := rows.Scan(&name); err != nil {
                        rows.Close()
                        log.Fatal(err)
                }
                tables = append(tables, name)
        }
        rows.Close()

        purged := map[string]bool{}
        for _, table := range VOLATILE {
                purged[table] = true
        }

        fmt.Printf("%-38s %10s  %s\n", "TABEL", "BARIS", "AKSI")
        for _, table := range tables {
                var count int64
                _ = work.QueryRow("SELECT count(*) FROM \"" + table + "\"").Scan(&count)
                action := "dipertahankan"
                if purged[table] {
                        action = "dibersihkan"
                        if _, err := work.Exec("DELETE FROM \"" + table + "\""); err != nil {
                                log.Fatalf("gagal membersihkan %s: %v", table, err)
                        }
                }
                fmt.Printf("%-38s %10d  %s\n", table, count, action)
        }

        // Kolom required_fields pada sebagian produk berisi JSON opsi "server"
        // hasil parsing salah dari supplier (puluhan ribu opsi karakter acak,
        // sampai 3.7MB per baris) — itu yang membuat database membengkak ke
        // ~150MB. Pada seed, field opsi raksasa itu dibuang; field wajar (User
        // ID dsb.) dipertahankan supaya checkout tetap berfungsi.
        sanitizeRequiredFields(work)

        if _, err := work.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
                log.Fatalf("checkpoint gagal: %v", err)
        }
        if _, err := work.Exec("VACUUM"); err != nil {
                log.Fatalf("VACUUM gagal: %v", err)
        }

        if err := work.Close(); err != nil {
                log.Fatal(err)
        }

        if err := os.MkdirAll(filepath.Dir(outputPath), 0o750); err != nil {
                log.Fatal(err)
        }
        if err := copyFile(snapshot, outputPath); err != nil {
                log.Fatal(err)
        }
        info, err := os.Stat(outputPath)
        if err != nil {
                log.Fatal(err)
        }
        fmt.Printf("\nSeed tertulis: %s (%.2f MB)\n", outputPath, float64(info.Size())/1024/1024)
}

func copyFile(source, target string) error {
        input, err := os.Open(source)
        if err != nil {
                return err
        }
        defer input.Close()
        output, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
        if err != nil {
                return err
        }
        _, copyErr := output.ReadFrom(input)
        closeErr := output.Close()
        if copyErr != nil {
                return copyErr
        }
        return closeErr
}

// sanitizeRequiredFields membuang field select berisi ribuan opsi sampah
// (produk dengan required_fields > 64KB) sambil mempertahankan field wajar
// seperti User ID. Kolom ini NOT NULL, jadi produk tanpa field tersisa
// diberi konfigurasi standar.
func sanitizeRequiredFields(db *sql.DB) {
        rows, err := db.Query(`SELECT id, required_fields FROM products WHERE length(required_fields) > 65536`)
        if err != nil {
                log.Fatalf("gagal membaca required_fields: %v", err)
        }
        type item struct {
                id      string
                payload string
        }
        var items []item
        for rows.Next() {
                var it item
                if err := rows.Scan(&it.id, &it.payload); err != nil {
                        rows.Close()
                        log.Fatal(err)
                }
                items = append(items, it)
        }
        rows.Close()
        if len(items) == 0 {
                return
        }
        const fallback = `[{"name":"id","label":"User ID","type":"text","placeholder":"User ID / Nickname","required":true}]`
        for _, it := range items {
                var fields []map[string]interface{}
                clean := make([]map[string]interface{}, 0, 2)
                if json.Unmarshal([]byte(it.payload), &fields) == nil {
                        for _, field := range fields {
                                encoded, err := json.Marshal(field)
                                if err != nil || len(encoded) > 8192 {
                                        continue // field terlalu besar (opsi sampah) — buang
                                }
                                if options, ok := field["options"].([]interface{}); ok && len(options) > 100 {
                                        continue // daftar opsi raksasa — buang
                                }
                                clean = append(clean, field)
                        }
                }
                value := fallback
                if len(clean) > 0 {
                        encoded, err := json.Marshal(clean)
                        if err == nil {
                                value = string(encoded)
                        }
                }
                if _, err := db.Exec(`UPDATE products SET required_fields = ? WHERE id = ?`, value, it.id); err != nil {
                        log.Fatalf("gagal memperbarui required_fields: %v", err)
                }
        }
        fmt.Printf("required_fields disane-kan pada %d produk (payload > 64KB dibersihkan)\n", len(items))
}
