package plugins

import (
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// RegisterAll atomically loads every built-in plugin through Manager.
func RegisterAll(a *core.App, r *commands.Registry, downloaderEnabled bool) {
	if a == nil || r == nil {
		return
	}
	m := NewManager(a, r, downloaderEnabled)
	if err := m.Reload(); err != nil {
		a.LogPluginEvent("initial load", "all", err)
	}
}
