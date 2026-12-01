package bot

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/polymorfa/hypermeow/store/sqlstore"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"io"
	"log"
	"mountstore/internal/bot/botview"
	"mountstore/internal/bot/bridge"
	botcommands "mountstore/internal/bot/commands"
	botcore "mountstore/internal/bot/core"
	botdatabase "mountstore/internal/bot/database"
	botplugins "mountstore/internal/bot/plugins"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type botInstance struct {
	cancel     context.CancelFunc
	done       chan struct{}
	appDB      *sql.DB
	waStore    *sqlstore.Container
	app        *botcore.App
	startedAt  time.Time
	commands   int
	pluginLoad func() error
}
type Manager struct {
	opts         Options
	bridge       *bridge.Bridge
	mu           sync.Mutex
	instance     *botInstance
	lastError    string
	actionMu     sync.Mutex
	lastAction   string
	lastActionAt time.Time
	logMu        sync.Mutex
	logs         []botview.LogEntry
	botDB        *sql.DB
	stdLog       *log.Logger
}

func NewManager(storeDBPath string) *Manager {
	opts := OptionsFromEnv(storeDBPath)
	br, err := bridge.Open(opts.StoreDBPath)
	if err != nil {
		log.Printf("[BOT] bridge tidak tersedia: %v", err)
		return nil
	}
	m := &Manager{opts: opts, bridge: br}
	m.captureStdLog()
	if opts.Enabled {
		br.SetStatus(func(s *bridge.Status) {
			s.Enabled = true
			s.BotName = opts.Name
			s.Prefix = opts.Prefix
			s.Timezone = opts.Timezone
			s.AuthMode = opts.AuthMode
			s.NotifyAdmins = true
			s.LastError = "menyiapkan bot..."
		})
		if err := m.Start(); err == nil {
			m.record("bot", "start", "bot WhatsApp dimulai otomatis saat server boot")
		}
	} else {
		br.SetStatus(func(s *bridge.Status) {
			s.Enabled = false
			s.BotName = opts.Name
			s.LastError = "bot dinonaktifkan lewat BOT_ENABLED=false"
		})
		m.record("bot", "info", "bot dinonaktifkan lewat BOT_ENABLED=false")
	}
	return m
}
func (m *Manager) Bridge() *bridge.Bridge { return m.bridge }
func (m *Manager) RuntimeStatus() botview.ManagerStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	running := m.instance != nil
	status := botview.ManagerStatus{Enabled: m.opts.Enabled, Running: running, LastError: m.lastError}
	if running {
		status.StartedAt = m.instance.startedAt
	}
	m.actionMu.Lock()
	status.LastAction = m.lastAction
	status.LastActionAt = m.lastActionAt
	m.actionMu.Unlock()
	return status
}
func (m *Manager) record(level, category, message string) {
	entry := botview.LogEntry{Time: time.Now(), Level: level, Category: category, Message: strings.TrimSpace(message)}
	m.logMu.Lock()
	m.logs = append(m.logs, entry)
	if len(m.logs) > 400 {
		m.logs = m.logs[len(m.logs)-400:]
	}
	m.logMu.Unlock()
	if db := m.botDBHandle(); db != nil {
		_, _ = db.Exec(`INSERT INTO bot_logs(level,category,message) VALUES(?,?,?)`, level, category, entry.Message)
	}
	if m.stdLog != nil {
		m.stdLog.Printf("[BOT][%s][%s] %s", strings.ToUpper(level), category, entry.Message)
	}
}
func (m *Manager) botDBHandle() *sql.DB {
	m.logMu.Lock()
	defer m.logMu.Unlock()
	if m.botDB != nil {
		return m.botDB
	}
	dsn := "file:" + strings.ReplaceAll(m.opts.BotDBPath, "\\", "/") + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(0)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil
	}
	m.botDB = db
	return db
}
func (m *Manager) RecentLogs(limit int) []botview.LogEntry {
	if limit <= 0 || limit > 400 {
		limit = 60
	}
	m.logMu.Lock()
	defer m.logMu.Unlock()
	if len(m.logs) == 0 {
		return nil
	}
	start := len(m.logs) - limit
	if start < 0 {
		start = 0
	}
	out := make([]botview.LogEntry, len(m.logs)-start)
	copy(out, m.logs[start:])
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

type ringLogWriter struct{ m *Manager }

func (w ringLogWriter) Write(p []byte) (int, error) {
	text := strings.TrimRight(string(p), "\r\n")
	if text != "" {
		level, category := "info", "app"
		lower := strings.ToLower(text)
		if strings.Contains(lower, "error") || strings.Contains(lower, "gagal") {
			level = "error"
		} else if strings.Contains(lower, "warn") {
			level = "warn"
		}
		if strings.Contains(text, "[BOT]") || strings.Contains(text, "pairing") || strings.Contains(text, "whatsapp") {
			category = "bot"
		}
		w.m.logMu.Lock()
		w.m.logs = append(w.m.logs, botview.LogEntry{Time: time.Now(), Level: level, Category: category, Message: text})
		if len(w.m.logs) > 400 {
			w.m.logs = w.m.logs[len(w.m.logs)-400:]
		}
		w.m.logMu.Unlock()
	}
	return len(p), nil
}
func (m *Manager) captureStdLog() {
	m.stdLog = log.New(io.MultiWriter(os.Stderr, ringLogWriter{m: m}), "", log.LstdFlags)
	log.SetOutput(m.stdLog.Writer())
}

type teeWaLogger struct {
	inner waLog.Logger
	m     *Manager
	level string
}

func (t teeWaLogger) outputf(level, msg string, args ...interface{}) {
	text := fmt.Sprintf(msg, args...)
	t.m.logMu.Lock()
	t.m.logs = append(t.m.logs, botview.LogEntry{Time: time.Now(), Level: strings.ToLower(level), Category: "whatsapp", Message: text})
	if len(t.m.logs) > 400 {
		t.m.logs = t.m.logs[len(t.m.logs)-400:]
	}
	t.m.logMu.Unlock()
}
func (t teeWaLogger) Errorf(msg string, args ...interface{}) { t.outputf("error", msg, args...) }
func (t teeWaLogger) Warnf(msg string, args ...interface{})  { t.outputf("warn", msg, args...) }
func (t teeWaLogger) Infof(msg string, args ...interface{})  { t.outputf("info", msg, args...) }
func (t teeWaLogger) Debugf(msg string, args ...interface{}) { t.outputf("debug", msg, args...) }
func (t teeWaLogger) Sub(module string) waLog.Logger {
	return teeWaLogger{inner: t.inner.Sub(module), m: t.m}
}

// SetPhoneNumber mengisi nomor bot untuk mode pairing dari Control Center
// (fallback saat BOT_PHONE_NUMBER kosong di .env).
func (m *Manager) SetPhoneNumber(phone string) {
	m.mu.Lock()
	m.opts.PhoneNumber = phone
	m.mu.Unlock()
}

// SetEnabled mengubah flag runtime bot tanpa perlu mengubah environment (.env).
// Dipakai Control Center admin agar bot tetap bisa dijalankan walau BOT_ENABLED=false di env.
func (m *Manager) SetEnabled(enabled bool) {
	m.mu.Lock()
	m.opts.Enabled = enabled
	m.mu.Unlock()
	if enabled {
		m.setLockedStatus(func(s *bridge.Status) {
			s.Enabled = true
			s.LastError = "bot diaktifkan manual dari Control Center"
		})
		m.record("bot", "info", "bot diaktifkan manual dari Control Center (runtime override)")
	}
}

func (m *Manager) Start() error {
	m.mu.Lock()
	if m.instance != nil {
		m.mu.Unlock()
		return fmt.Errorf("bot sudah berjalan")
	}
	if !m.opts.Enabled {
		m.setLockedStatus(func(s *bridge.Status) { s.LastError = "bot dinonaktifkan lewat BOT_ENABLED=false" })
		m.mu.Unlock()
		return fmt.Errorf("bot dinonaktifkan lewat BOT_ENABLED=false")
	}
	ctx, cancel := context.WithCancel(context.Background())
	inst := &botInstance{cancel: cancel, done: make(chan struct{}), startedAt: time.Now()}
	m.instance = inst
	m.mu.Unlock()
	go m.run(ctx, inst)
	m.markAction("start")
	m.record("bot", "start", "bot WhatsApp dijalankan dari Control Center")
	return nil
}
func (m *Manager) setLockedStatus(mutate func(*bridge.Status)) {
	if m.bridge != nil {
		m.bridge.SetStatus(mutate)
	}
}
func (m *Manager) markAction(action string) {
	m.actionMu.Lock()
	m.lastAction = action
	m.lastActionAt = time.Now()
	m.actionMu.Unlock()
}
func (m *Manager) Stop() error {
	m.mu.Lock()
	inst := m.instance
	if inst == nil {
		m.mu.Unlock()
		return fmt.Errorf("bot sedang tidak berjalan")
	}
	m.instance = nil
	m.mu.Unlock()
	inst.cancel()
	select {
	case <-inst.done:
	case <-time.After(5 * time.Second):
	}
	m.setLockedStatus(func(s *bridge.Status) {
		s.Started = false
		s.Connected = false
		s.PairingCode = ""
		s.LastError = "bot dihentikan manual dari Control Center"
	})
	m.markAction("stop")
	m.record("bot", "stop", "bot WhatsApp dihentikan dari Control Center")
	return nil
}
func (m *Manager) Restart() error {
	m.mu.Lock()
	wasRunning := m.instance != nil
	m.mu.Unlock()
	if wasRunning {
		if err := m.Stop(); err != nil {
			return err
		}
	}
	time.Sleep(500 * time.Millisecond)
	if err := m.Start(); err != nil {
		return err
	}
	m.markAction("restart")
	m.record("bot", "restart", "bot WhatsApp direstart dari Control Center")
	return nil
}
func (m *Manager) BotUsers(limit int) []botview.UserRow {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	db := m.botDBHandle()
	if db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT jid, last_seen FROM bot_users ORDER BY last_seen DESC LIMIT ?`, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	cutoff := time.Now().Add(-24 * time.Hour)
	var out []botview.UserRow
	for rows.Next() {
		var user botview.UserRow
		var seen sql.NullString
		if err := rows.Scan(&user.JID, &seen); err != nil {
			continue
		}
		if seen.Valid && seen.String != "" {
			if parsed, err := time.Parse("2006-01-02 15:04:05", strings.TrimSpace(seen.String)); err == nil {
				user.LastSeen = parsed.Local()
			} else {
				user.LastSeen, _ = time.Parse(time.RFC3339, seen.String)
			}
		}
		user.Active = user.LastSeen.After(cutoff)
		if phone := strings.Split(user.JID, "@")[0]; phone != user.JID {
			user.Store = phone
		}
		out = append(out, user)
	}
	return out
}
func (m *Manager) BotGroups(limit int) []botview.UserRow {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	db := m.botDBHandle()
	if db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT jid, name, last_seen FROM bot_groups ORDER BY last_seen DESC LIMIT ?`, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	cutoff := time.Now().Add(-24 * time.Hour)
	var out []botview.UserRow
	for rows.Next() {
		var group botview.UserRow
		var name sql.NullString
		var seen sql.NullString
		if err := rows.Scan(&group.JID, &name, &seen); err != nil {
			continue
		}
		if seen.Valid && seen.String != "" {
			if parsed, err := time.Parse("2006-01-02 15:04:05", strings.TrimSpace(seen.String)); err == nil {
				group.LastSeen = parsed.Local()
			} else {
				group.LastSeen, _ = time.Parse(time.RFC3339, seen.String)
			}
		}
		group.Active = group.LastSeen.After(cutoff)
		group.Store = name.String
		out = append(out, group)
	}
	return out
}
func (m *Manager) run(ctx context.Context, inst *botInstance) {
	defer close(inst.done)
	logger := teeWaLogger{inner: waLog.Stdout("BOT", "ERROR", true), m: m}
	m.setLockedStatus(func(s *bridge.Status) { s.LastError = "menyiapkan bot..." })
	if err := os.MkdirAll(filepath.Dir(m.opts.BotDBPath), 0755); err != nil {
		m.failRun(err, "siapkan folder database bot")
		return
	}
	if err := os.MkdirAll(filepath.Dir(m.opts.WADBPath), 0755); err != nil {
		m.failRun(err, "siapkan folder sesi WhatsApp")
		return
	}
	appDB, err := botdatabase.OpenApp(m.opts.BotDBPath)
	if err != nil {
		m.failRun(err, "buka database bot")
		return
	}
	inst.appDB = appDB
	if err := botdatabase.Migrate(appDB); err != nil {
		m.failRun(err, "migrasi database bot")
		return
	}
	m.logMu.Lock()
	m.botDB = appDB
	m.logMu.Unlock()
	waContainer, err := sqlstore.New(context.Background(), "sqlite",
		"file:"+strings.ReplaceAll(m.opts.WADBPath, "\\", "/")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", logger)
	if err != nil {
		m.failRun(err, "buka database sesi WhatsApp")
		return
	}
	inst.waStore = waContainer
	device, err := waContainer.GetFirstDevice(context.Background())
	if err != nil {
		m.failRun(err, "ambil perangkat sesi")
		return
	}
	registry := botcommands.NewRegistry(m.opts.Prefix)
	app := botcore.New(m.opts.Name, m.opts.Prefix, device, logger, appDB, registry, m.opts.OwnerNumbers, m.opts.AdminNumbers, m.opts.Currency)
	if err := app.LoadPersistedOwners(); err != nil {
		log.Printf("[BOT] muat owner tersimpan gagal: %v", err)
	}
	app.AutoReconnect = m.opts.AutoReconnect
	app.AutoRead = m.opts.AutoRead
	if err := app.LoadSettings(); err != nil {
		log.Printf("[BOT] muat pengaturan bot gagal: %v", err)
	}
	if m.opts.Timezone != "" {
		app.Timezone = m.opts.Timezone
	}
	inst.app = app
	botplugins.SetMountStore(m.bridge)
	m.bridge.Attach(app)
	manager := botplugins.NewManager(app, registry, m.opts.DownloaderEnabled, m.opts.MaxFileMB)
	if err := manager.Reload(); err != nil {
		m.failRun(err, "muat plugin")
		return
	}
	if err := app.LoadCustomCommands(); err != nil {
		log.Printf("[BOT] muat custom command gagal: %v", err)
	}
	app.RegisterEvents()
	app.StartPollCleanup()
	m.mu.Lock()
	if inst == m.instance {
		inst.commands = len(registry.List())
	}
	m.mu.Unlock()
	m.setLockedStatus(func(s *bridge.Status) {
		s.Started = true
		s.StartedAt = inst.startedAt
		s.Commands = len(registry.List())
		s.LastError = ""
	})
	syncAdminNumbers(m.bridge)
	go adminNumbersLoop(ctx, m.bridge)
	connect := func() error {
		if device.ID == nil {
			mode := m.opts.AuthMode
			if mode != "qr" && mode != "pairing" {
				mode = "pairing"
			}
			if mode == "pairing" && m.opts.PhoneNumber == "" {
				return fmt.Errorf("BOT_PHONE_NUMBER belum diisi (isi di .env untuk mode pairing)")
			}
			if mode == "pairing" {
				return app.ConnectPairing(ctx, m.opts.PhoneNumber)
			}
			return app.ConnectQR(ctx)
		}
		return app.ConnectExisting()
	}
	if err := connect(); err != nil {
		m.setLockedStatus(func(s *bridge.Status) { s.LastError = err.Error() })
		log.Printf("[BOT] koneksi WhatsApp gagal (akan dicoba ulang): %v", err)
		go retryLoop(ctx, connect, m.bridge)
	}
	go statusLoop(ctx, app, m.bridge, app.DevicePhone())
	<-ctx.Done()
	if app.WA != nil {
		app.WA.Disconnect()
	}
	m.logMu.Lock()
	m.botDB = nil
	m.logMu.Unlock()
	_ = appDB.Close()
	_ = waContainer.Close()
	m.record("bot", "stop", "runtime bot berhenti dan koneksi database ditutup")
}
func (m *Manager) failRun(err error, stage string) {
	m.mu.Lock()
	m.lastError = stage + ": " + err.Error()
	m.mu.Unlock()
	m.setLockedStatus(func(s *bridge.Status) { s.LastError = stage + ": " + err.Error() })
	m.record("error", "bot", stage+" gagal: "+err.Error())
	log.Printf("[BOT] %s gagal: %v", stage, err)
}
