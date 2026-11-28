package database

import (
        "database/sql"
        "fmt"
        // Driver SQLite murni Go (tanpa CGO) — wajib untuk build serverless
        // (Vercel); nama driver terdaftar sebagai "sqlite".
        _ "github.com/glebarez/go-sqlite"
        "os"
        "path/filepath"
)

func OpenApp(path string) (*sql.DB, error) {
        if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
                return nil, err
        }
        db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
        if err != nil {
                return nil, err
        }
        db.SetMaxOpenConns(1)
        if err = db.Ping(); err != nil {
                db.Close()
                return nil, err
        }
        return db, nil
}
func Migrate(db *sql.DB) error {
        schema := []string{
                `CREATE TABLE IF NOT EXISTS products(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,price INTEGER NOT NULL CHECK(price>=0),stock INTEGER NOT NULL CHECK(stock>=0),active INTEGER NOT NULL DEFAULT 1,created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS orders(id INTEGER PRIMARY KEY AUTOINCREMENT,buyer TEXT NOT NULL,product_id INTEGER NOT NULL,quantity INTEGER NOT NULL,unit_price INTEGER NOT NULL,total INTEGER NOT NULL,status TEXT NOT NULL DEFAULT 'PENDING',created_at DATETIME DEFAULT CURRENT_TIMESTAMP,FOREIGN KEY(product_id) REFERENCES products(id))`,
                `CREATE TABLE IF NOT EXISTS profiles(jid TEXT PRIMARY KEY,xp INTEGER NOT NULL DEFAULT 0,level INTEGER NOT NULL DEFAULT 1,coins INTEGER NOT NULL DEFAULT 0,last_daily TEXT NOT NULL DEFAULT '')`,
                `CREATE TABLE IF NOT EXISTS plugin_state(name TEXT PRIMARY KEY, enabled INTEGER NOT NULL DEFAULT 1, version INTEGER NOT NULL DEFAULT 1, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS app_settings(key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS bot_logs(id INTEGER PRIMARY KEY AUTOINCREMENT, level TEXT NOT NULL, category TEXT NOT NULL, message TEXT NOT NULL, created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS custom_commands(name TEXT PRIMARY KEY,description TEXT NOT NULL,category TEXT NOT NULL,response TEXT NOT NULL,created_at DATETIME DEFAULT CURRENT_TIMESTAMP,updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS disabled_commands(name TEXT PRIMARY KEY,disabled_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS command_metadata(name TEXT PRIMARY KEY,description TEXT NOT NULL,category TEXT NOT NULL,updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS user_roles(jid TEXT NOT NULL, role TEXT NOT NULL, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(jid,role))`,
                `CREATE TABLE IF NOT EXISTS user_limits(jid TEXT PRIMARY KEY, remaining INTEGER NOT NULL DEFAULT 0, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS jadibot_sessions(phone TEXT PRIMARY KEY, owner_jid TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending', pairing_code TEXT, qr_token TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS broadcast_log(id INTEGER PRIMARY KEY AUTOINCREMENT, sender TEXT NOT NULL, target TEXT NOT NULL, message TEXT NOT NULL, audience TEXT NOT NULL DEFAULT 'all', delivered INTEGER NOT NULL DEFAULT 0, created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS viewonce_log(id INTEGER PRIMARY KEY AUTOINCREMENT, chat TEXT NOT NULL, sender TEXT NOT NULL, message_id TEXT NOT NULL, media_type TEXT NOT NULL DEFAULT 'text', forwarded_to TEXT, captured_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS bot_config(key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS bot_groups(jid TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '', last_seen DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS bot_users(jid TEXT PRIMARY KEY, last_seen DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS feature_flags(feature TEXT NOT NULL, role TEXT NOT NULL, chat TEXT NOT NULL, value TEXT NOT NULL DEFAULT '1', updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(feature, role, chat))`,
                `CREATE TABLE IF NOT EXISTS store_lists(id INTEGER PRIMARY KEY AUTOINCREMENT, chat TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'LIST', updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, UNIQUE(chat, key))`,
                `CREATE TABLE IF NOT EXISTS nowa_cache(prefix TEXT PRIMARY KEY, hits TEXT NOT NULL DEFAULT '', misses TEXT NOT NULL DEFAULT '', checked_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS bot_calls(id INTEGER PRIMARY KEY AUTOINCREMENT, caller TEXT NOT NULL, target TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'queued', created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS flashlight_state(device TEXT PRIMARY KEY, enabled INTEGER NOT NULL DEFAULT 0, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS device_specs(id INTEGER PRIMARY KEY AUTOINCREMENT, device TEXT NOT NULL, cpu TEXT NOT NULL DEFAULT '', ram_mb INTEGER NOT NULL DEFAULT 0, os TEXT NOT NULL DEFAULT '', updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS qris_config(id INTEGER PRIMARY KEY, owner_jid TEXT NOT NULL, label TEXT NOT NULL DEFAULT 'QRIS', payload TEXT NOT NULL, mime_type TEXT NOT NULL DEFAULT 'image/png', image_url TEXT NOT NULL DEFAULT '', active INTEGER NOT NULL DEFAULT 1, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
                `CREATE TABLE IF NOT EXISTS qris_payments(txid TEXT PRIMARY KEY, chat TEXT NOT NULL, payer TEXT NOT NULL, amount REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'PENDING', note TEXT NOT NULL DEFAULT '', created_at DATETIME DEFAULT CURRENT_TIMESTAMP, confirmed_at DATETIME)`,
                `CREATE TABLE IF NOT EXISTS audit_log(id INTEGER PRIMARY KEY AUTOINCREMENT, actor TEXT NOT NULL, action TEXT NOT NULL, target TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '', created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
        }
        for _, q := range schema {
                if _, err := db.Exec(q); err != nil {
                        return fmt.Errorf("migration: %w", err)
                }
        }

        // CREATE TABLE IF NOT EXISTS tidak mengubah tabel lama. Tambahkan kolom
        // updated_at secara kompatibel agar database mountbot.db yang sudah ada
        // tetap dapat dipakai tanpa dihapus atau dibuat ulang.
        if err := ensureColumn(db, "plugin_state", "updated_at", "DATETIME"); err != nil {
                return fmt.Errorf("plugin_state.updated_at migration: %w", err)
        }
        if _, err := db.Exec(`UPDATE plugin_state SET updated_at = CURRENT_TIMESTAMP WHERE updated_at IS NULL`); err != nil {
                return fmt.Errorf("backfill plugin_state.updated_at: %w", err)
        }
        return nil
}

func ensureColumn(db *sql.DB, table, column, definition string) error {
        // Nama tabel/kolom berasal dari konstanta internal pemanggil, bukan input user.
        rows, err := db.Query("PRAGMA table_info(" + table + ")")
        if err != nil {
                return err
        }
        found := false
        for rows.Next() {
                var cid, notnull, pk int
                var name, dataType string
                var defaultValue any
                if err = rows.Scan(&cid, &name, &dataType, &notnull, &defaultValue, &pk); err != nil {
                        rows.Close()
                        return err
                }
                if name == column {
                        found = true
                        break
                }
        }
        if err = rows.Err(); err != nil {
                rows.Close()
                return err
        }
        if err = rows.Close(); err != nil {
                return err
        }
        if found {
                return nil
        }
        _, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
        return err
}
