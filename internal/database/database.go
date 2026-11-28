package database

import (
        "fmt"
        "os"
        "path/filepath"
        "time"

        // glebarez/sqlite = driver SQLite murni Go (tanpa CGO) agar binary
        // yang sama bisa berjalan di VPS maupun di platform serverless
        // seperti Vercel (build serverless tidak mengizinkan CGO).
        "github.com/glebarez/sqlite"
        "gorm.io/gorm"
        "gorm.io/gorm/logger"
)

func Open(path string) (*gorm.DB, error) {
        if path == "" {
                return nil, fmt.Errorf("database path is required")
        }
        if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
                return nil, fmt.Errorf("create database directory: %w", err)
        }
        // Param DSN mengikuti sintaks modernc/glebarez: _pragma=... diterapkan
        // ke SEMUA koneksi pool (lebih aman daripada pragma per-koneksi) dan
        // _txlock=immediate menjaga perilaku transaksi tulis yang sama
        // seperti driver lama (mattn) — BEGIN langsung mengunci write.
        dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate", path)
        db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
                Logger: logger.Default.LogMode(logger.Warn),
                NowFunc: func() time.Time {
                        return time.Now().UTC()
                },
        })
        if err != nil {
                return nil, fmt.Errorf("open sqlite database: %w", err)
        }
        sqlDB, err := db.DB()
        if err != nil {
                return nil, fmt.Errorf("access sqlite pool: %w", err)
        }
        sqlDB.SetMaxOpenConns(4)
        sqlDB.SetMaxIdleConns(2)
        sqlDB.SetConnMaxLifetime(time.Hour)
        for _, pragma := range []string{
                "PRAGMA journal_mode=WAL",
                "PRAGMA foreign_keys=ON",
                "PRAGMA busy_timeout=5000",
                "PRAGMA synchronous=NORMAL",
        } {
                if err := db.Exec(pragma).Error; err != nil {
                        _ = sqlDB.Close()
                        return nil, fmt.Errorf("apply %s: %w", pragma, err)
                }
        }
        if err := Migrate(db); err != nil {
                _ = sqlDB.Close()
                return nil, err
        }
        return db, nil
}

func Close(db *gorm.DB) error {
        sqlDB, err := db.DB()
        if err != nil {
                return err
        }
        return sqlDB.Close()
}

func IntegrityCheck(db *gorm.DB) (string, error) {
        var result string
        if err := db.Raw("PRAGMA integrity_check").Scan(&result).Error; err != nil {
                return "", err
        }
        return result, nil
}
