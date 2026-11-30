package database

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	_ "github.com/tursodatabase/libsql-client-go/libsql"
	"gorm.io/gorm"
)

func openRemote(url string) (*gorm.DB, error) {
	if !strings.HasPrefix(url, "libsql://") && !strings.HasPrefix(url, "https://") &&
		!strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "wss://") && !strings.HasPrefix(url, "ws://") {
		return nil, fmt.Errorf("DATABASE_URL harus memakai skema libsql:// atau https:// (contoh: libsql://nama-db.turso.io?authToken=...)")
	}
	conn, err := sql.Open("libsql", url)
	if err != nil {
		return nil, fmt.Errorf("open libsql: %w", err)
	}
	conn.SetMaxOpenConns(4)
	conn.SetMaxIdleConns(2)
	conn.SetConnMaxLifetime(30 * time.Minute)
	conn.SetConnMaxIdleTime(5 * time.Minute)
	pingCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("koneksi libsql gagal: %w", err)
	}
	db, err := gorm.Open(sqlite.Dialector{DriverName: "libsql", Conn: conn}, gormConfig())
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("init gorm libsql: %w", err)
	}
	if err := Migrate(db); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return db, nil
}

func SeedRemoteCatalog(db *gorm.DB, openSeedBytes func() ([]byte, error)) error {
	if !RemoteEnabled() || db == nil {
		return nil
	}
	var count int64
	if err := db.Table("products").Count(&count).Error; err != nil {
		return fmt.Errorf("cek katalog remote: %w", err)
	}
	if count > 0 {
		return nil
	}
	seedBytes, err := openSeedBytes()
	if err != nil {
		return fmt.Errorf("baca seed ter-embed: %w", err)
	}
	dir, err := os.MkdirTemp("", "mountseed")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	seedPath := filepath.Join(dir, "seed.db")
	if err := os.WriteFile(seedPath, seedBytes, 0o600); err != nil {
		return err
	}
	seedConn, err := sql.Open("sqlite", seedPath)
	if err != nil {
		return err
	}
	defer seedConn.Close()
	for _, table := range []string{"categories", "products", "payment_methods", "settings"} {
		if err := copyTable(seedConn, db, table); err != nil {
			return fmt.Errorf("seed remote %s: %w", table, err)
		}
	}
	return nil
}

func copyTable(src *sql.DB, dst *gorm.DB, table string) error {
	rows, err := src.Query("SELECT * FROM " + table)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	placeholders := make([]string, len(columns))
	for i := range placeholders {
		placeholders[i] = "?"
	}
	insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		table, strings.Join(columns, ","), strings.Join(placeholders, ","))
	return dst.Transaction(func(tx *gorm.DB) error {
		for rows.Next() {
			values := make([]any, len(columns))
			ptrs := make([]any, len(columns))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return err
			}

			for i, v := range values {
				if b, ok := v.([]byte); ok {
					values[i] = string(b)
				}
			}
			if err := tx.Exec(insertSQL, values...).Error; err != nil {
				if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "duplicate") {
					continue
				}
				return err
			}
		}
		return rows.Err()
	})
}

var _ = io.Discard
