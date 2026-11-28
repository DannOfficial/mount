package plugins

import (
	"fmt"
	"strings"
	"sync"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// Manager reloads the compiled-in plugin set atomically. Go source files are
// compiled into the executable; adding a new .go file still requires restart.
type Manager struct {
	app               *core.App
	target            *commands.Registry
	downloaderEnabled bool
	maxFileMB         int
	mu                sync.Mutex
	generation        uint64
	disabled          map[string]bool
}

func NewManager(app *core.App, target *commands.Registry, downloaderEnabled bool, maxFileMB ...int) *Manager {
	limit := 20
	if len(maxFileMB) > 0 && maxFileMB[0] > 0 {
		limit = maxFileMB[0]
	}
	m := &Manager{app: app, target: target, downloaderEnabled: downloaderEnabled, maxFileMB: limit, disabled: make(map[string]bool)}
	if app != nil {
		app.ReloadPlugins = m.Reload
		app.SetPluginEnabled = m.SetEnabled
		app.PluginStates = m.States
		app.OnMediaMessage = HookWinkMedia
		SetWinkApp(app)
		if app.DB != nil {
			rows, err := app.DB.Query(`SELECT name, enabled FROM plugin_state`)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var name string
					var enabled bool
					if rows.Scan(&name, &enabled) == nil && !enabled {
						m.disabled[name] = true
					}
				}
			}
		}
	}
	return m
}
func (m *Manager) Reload() error {
	if m == nil || m.app == nil || m.target == nil {
		return fmt.Errorf("plugin manager belum terinisialisasi")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyLocked()
}

func (m *Manager) SetEnabled(name string, enabled bool) error {
	if m == nil || m.app == nil || m.target == nil {
		return fmt.Errorf("plugin manager belum terinisialisasi")
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if !knownPlugin(name) {
		return fmt.Errorf("plugin tidak dikenal: %s", name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if enabled {
		delete(m.disabled, name)
	} else {
		m.disabled[name] = true
	}
	return m.applyLocked()
}

func (m *Manager) States() map[string]bool {
	if m == nil {
		return map[string]bool{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	states := make(map[string]bool)
	for _, name := range pluginNames() {
		states[name] = !m.disabled[name]
	}
	return states
}

func (m *Manager) applyLocked() error {
	tmp := commands.NewRegistry(m.target.Prefix)
	registerEnabled(m.app, tmp, m.downloaderEnabled, m.maxFileMB, m.disabled)
	list := tmp.List()
	if len(list) == 0 {
		return fmt.Errorf("tidak ada command plugin yang terdaftar")
	}
	m.target.Replace(list)
	if err := m.app.LoadCustomCommands(); err != nil {
		return fmt.Errorf("apply dashboard command overrides: %w", err)
	}
	m.generation++
	if m.app.DB != nil {
		for _, name := range pluginNames() {
			enabled := !m.disabled[name]
			flag := 0
			if enabled {
				flag = 1
			}
			if _, err := m.app.DB.Exec(`INSERT INTO plugin_state(name, enabled, version, updated_at) VALUES(?, ?, ?, CURRENT_TIMESTAMP) ON CONFLICT(name) DO UPDATE SET enabled=excluded.enabled, version=excluded.version, updated_at=CURRENT_TIMESTAMP`, name, flag, m.generation); err != nil {
				m.app.LogPluginEvent("persist state", name, err)
			}
		}
	}
	m.app.LogPluginEvent("reload", fmt.Sprintf("generation-%d (%d commands)", m.generation, len(list)), nil)
	return nil
}

func pluginNames() []string {
	return []string{"basic", "tools", "text", "fun", "info", "store", "mountstore", "rpg", "games", "group", "owner", "downloader", "wink", "broadcast", "jadibot", "config", "mode", "controller", "flashlight", "call", "configpanel", "device", "qris"}
}
func knownPlugin(name string) bool {
	for _, n := range pluginNames() {
		if n == name {
			return true
		}
	}
	return false
}

func registerEnabled(a *core.App, r *commands.Registry, downloaderEnabled bool, maxFileMB int, disabled map[string]bool) {
	if !disabled["basic"] {
		registerBasic(a, r)
	}
	if !disabled["tools"] {
		registerTools(a, r)
	}
	if !disabled["text"] {
		registerText(a, r)
	}
	if !disabled["fun"] {
		registerFun(a, r)
	}
	if !disabled["info"] {
		registerInfo(a, r)
	}
	if !disabled["store"] {
		registerStore(a, r)
	}
	if !disabled["mountstore"] {
		registerMountStore(a, r)
	}
	if !disabled["rpg"] {
		registerRPG(a, r)
	}
	if !disabled["games"] {
		registerGames(a, r)
	}
	if !disabled["group"] {
		registerGroup(a, r)
	}
	if !disabled["owner"] {
		registerOwner(a, r)
	}
	if !disabled["downloader"] {
		registerDownloader(a, r, downloaderEnabled, maxFileMB)
	}
	if !disabled["wink"] {
		registerWink(a, r)
	}
	if !disabled["alight"] {
		registerAlight(a, r)
	}
	if !disabled["broadcast"] {
		registerBroadcast(a, r)
	}
	if !disabled["jadibot"] {
		registerJadibot(a, r)
	}
	if !disabled["nowa"] {
		registerNowa(a, r)
	}
	if !disabled["config"] {
		registerConfig(a, r)
	}
	if !disabled["mode"] {
		registerMode(a, r)
	}
	if !disabled["controller"] {
		registerController(a, r)
	}
	if !disabled["flashlight"] {
		registerFlashlight(a, r)
	}
	if !disabled["call"] {
		registerCall(a, r)
	}
	if !disabled["configpanel"] {
		registerConfigPanel(a, r)
	}
	if !disabled["device"] {
		registerDevice(a, r)
	}
	if !disabled["qris"] {
		registerQris(a, r)
	}
}

func registerAll(a *core.App, r *commands.Registry, downloaderEnabled bool, maxFileMB int) {
	registerBasic(a, r)
	registerTools(a, r)
	registerText(a, r)
	registerFun(a, r)
	registerInfo(a, r)
	registerStore(a, r)
	registerMountStore(a, r)
	registerRPG(a, r)
	registerGames(a, r)
	registerGroup(a, r)
	registerOwner(a, r)
	registerDownloader(a, r, downloaderEnabled, maxFileMB)
	registerWink(a, r)
	registerAlight(a, r)
	registerBroadcast(a, r)
	registerJadibot(a, r)
	registerNowa(a, r)
	registerConfig(a, r)
	registerMode(a, r)
	registerController(a, r)
	registerFlashlight(a, r)
	registerCall(a, r)
	registerConfigPanel(a, r)
	registerDevice(a, r)
	registerQris(a, r)
}
