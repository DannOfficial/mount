package core

import (
        "context"
        "database/sql"
        "encoding/base64"
        "fmt"
        "io"
        "net"
        "net/http"
        "os"
        "path/filepath"
        "testing"
        "time"

        _ "github.com/glebarez/go-sqlite"
)

func TestDashboardDiag(t *testing.T) {
        tmp, err := os.CreateTemp("", "diag-*.db")
        if err != nil {
                t.Fatal(err)
        }
        tmp.Close()
        defer os.Remove(tmp.Name())
        db, err := sql.Open("sqlite", tmp.Name()+"?_pragma=journal_mode(WAL)")
        if err != nil {
                t.Fatal(err)
        }
        defer db.Close()
        for _, q := range []string{
                `CREATE TABLE IF NOT EXISTS custom_commands(name TEXT PRIMARY KEY,description TEXT NOT NULL,category TEXT NOT NULL,response TEXT NOT NULL)`,
                `CREATE TABLE IF NOT EXISTS bot_logs(id INTEGER PRIMARY KEY AUTOINCREMENT,level TEXT NOT NULL,category TEXT NOT NULL,message TEXT NOT NULL)`,
                `CREATE TABLE IF NOT EXISTS jadibot_sessions(phone TEXT PRIMARY KEY, owner_jid TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending')`,
                `CREATE TABLE IF NOT EXISTS bot_config(key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
                `CREATE TABLE IF NOT EXISTS users(jid TEXT PRIMARY KEY)`,
                `INSERT INTO users(jid) VALUES('6281@s.whatsapp.net')`,
        } {
                if _, err := db.Exec(q); err != nil {
                        t.Fatalf("migrate %q: %v", q[:40], err)
                }
        }
        app := &App{DB: db, Name: "diag"}

        // free loopback port
        ln, err := net.Listen("tcp", "127.0.0.1:0")
        if err != nil {
                t.Fatal(err)
        }
        addr := ln.Addr().String()
        ln.Close()

        if err := app.StartAdminServer(addr, "tok123"); err != nil {
                t.Fatal(err)
        }
        time.Sleep(150 * time.Millisecond)

        auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":tok123"))
        get := func(path string) (int, string) {
                req, _ := http.NewRequestWithContext(context.Background(), "GET", "http://"+addr+path, nil)
                req.Header.Set("Authorization", auth)
                resp, err := http.DefaultClient.Do(req)
                if err != nil {
                        return 0, "ERR:" + err.Error()
                }
                defer resp.Body.Close()
                b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
                return resp.StatusCode, string(b)
        }

        for _, p := range []string{"/editor", "/api/files", "/api/database"} {
                code, body := get(p)
                preview := body
                if len(preview) > 120 {
                        preview = preview[:120] + "...(" + fmt.Sprint(len(body)) + " bytes)"
                }
                t.Logf("GET %s -> HTTP %d | %s", p, code, preview)
        }

        // Prove listProjectFiles finds sources once the project root is resolved
        // (chdir to the parent of the package dir, which is the project root).
        wd, _ := os.Getwd()
        parent, _ := filepath.Abs(filepath.Join(wd, ".."))
        if err := os.Chdir(parent); err == nil {
                files := listProjectFiles()
                t.Logf("listProjectFiles from %s -> %d files (e.g. %q)", parent, len(files), firstNonEmpty(files))
                if len(files) == 0 {
                        t.Errorf("expected project source files, got none")
                }
                _ = os.Chdir(wd)
        }
}

func firstNonEmpty(s []string) string {
        for _, v := range s {
                return v
        }
        return ""
}
