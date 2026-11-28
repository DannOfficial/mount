package database

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"mountstore/migrations"
)

var migrationFiles fs.FS = migrations.FS

type migration struct {
	name    string
	content string
}

func Migrate(db *gorm.DB) error {
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		checksum TEXT NOT NULL,
		applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`).Error; err != nil {
		return fmt.Errorf("initialize migration ledger: %w", err)
	}
	entries, err := fs.ReadDir(migrationFiles, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	migrations := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		content, err := fs.ReadFile(migrationFiles, entry.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		migrations = append(migrations, migration{name: entry.Name(), content: string(content)})
	}
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].name < migrations[j].name })
	files := make(map[string]bool, len(migrations))
	for _, m := range migrations {
		files[m.name] = true
	}
	var versions []string
	if err := db.Raw("SELECT version FROM schema_migrations").Scan(&versions).Error; err != nil {
		return fmt.Errorf("read migration ledger: %w", err)
	}
	for _, version := range versions {
		if !files[version] {
			return fmt.Errorf("applied migration %s file is missing", version)
		}
	}
	for _, m := range migrations {
		checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(m.content)))
		err := db.Transaction(func(tx *gorm.DB) error {
			var record struct{ Checksum string }
			result := tx.Table("schema_migrations").Where("version = ?", m.name).Limit(1).Find(&record)
			if result.Error != nil {
				return fmt.Errorf("check migration %s: %w", m.name, result.Error)
			}
			if result.RowsAffected > 0 {
				if record.Checksum != checksum {
					return fmt.Errorf("migration %s checksum mismatch", m.name)
				}
				return nil
			}
			if err := tx.Exec(m.content).Error; err != nil {
				return fmt.Errorf("execute migration %s: %w", m.name, err)
			}
			return tx.Exec("INSERT INTO schema_migrations(version, checksum, applied_at) VALUES(?, ?, ?)", m.name, checksum, time.Now().UTC()).Error
		})
		if err != nil {
			return err
		}
	}
	return nil
}
