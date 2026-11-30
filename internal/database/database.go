package database

import (
        "fmt"
        "log"
        "os"
        "path/filepath"
        "strings"
        "time"

        "github.com/glebarez/sqlite"
        "gorm.io/gorm"
        "gorm.io/gorm/logger"
)

// Open connects to the primary database.
//
// When a remote database URL is configured — LIBSQL_URL, or DATABASE_URL when
// it carries a libsql:// / https:// / wss:// scheme (e.g.
// "libsql://your-db.turso.io?authToken=...") — the connection is routed to
// that remote SQLite database so every serverless instance shares one
// persistent state: orders, payments, and settings survive cold starts and
// the /orders/:id/pay page keeps working across instances. Other
// DATABASE_URL shapes (e.g. platform-injected "file:" paths) are ignored in
// favour of the local SQLite file at path.
func Open(path string) (*gorm.DB, error) {
        if url := remoteURL(); url != "" {
                return openRemote(url)
        }
        return openLocal(path)
}

func remoteURL() string {
        for _, key := range []string{"LIBSQL_URL", "DATABASE_URL"} {
                value := strings.TrimSpace(os.Getenv(key))
                if value == "" {
                        continue
                }
                if strings.HasPrefix(value, "libsql://") || strings.HasPrefix(value, "https://") ||
                        strings.HasPrefix(value, "wss://") || strings.HasPrefix(value, "ws://") {
                        return value
                }
                if key == "LIBSQL_URL" {
                        // An explicit LIBSQL_URL that is not remote is a configuration
                        // error worth surfacing rather than silently ignoring.
                        log.Printf("[database] LIBSQL_URL terabaikan: skema tidak dikenali")
                }
        }
        return ""
}

func gormConfig() *gorm.Config {
        return &gorm.Config{
                Logger: logger.Default.LogMode(logger.Warn),
                NowFunc: func() time.Time {
                        return time.Now().UTC()
                },
        }
}

func openLocal(path string) (*gorm.DB, error) {
        if path == "" {
                return nil, fmt.Errorf("database path is required")
        }
        if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
                return nil, fmt.Errorf("create database directory: %w", err)
        }
        dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate", path)
        db, err := gorm.Open(sqlite.Open(dsn), gormConfig())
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
        if db == nil {
                return nil
        }
        sqlDB, err := db.DB()
        if err != nil {
                return err
        }
        return sqlDB.Close()
}
func IntegrityCheck(db *gorm.DB) (string, error) {
        if RemoteEnabled() {
                return "ok (remote libsql: integrity check skipped)", nil
        }
        var result string
        if err := db.Raw("PRAGMA integrity_check").Scan(&result).Error; err != nil {
                return "", err
        }
        return result, nil
}

// RemoteEnabled reports whether the app runs on a shared remote database.
func RemoteEnabled() bool {
        return strings.TrimSpace(os.Getenv("DATABASE_URL")) != ""
}
