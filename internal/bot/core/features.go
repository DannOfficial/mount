package core

import (
	"database/sql"
	"fmt"
	"strings"
)

// FeatureScope enumerates the access tiers and chat scopes a feature can be
// gated by. The same feature key can resolve to different states depending on
// the caller's role and whether the chat is private or a group.
type FeatureScope string

const (
	ScopeOwner      FeatureScope = "owner"
	ScopeAdmin      FeatureScope = "admin"
	ScopePremium    FeatureScope = "premium"
	ScopeEnterprise FeatureScope = "enterprise"
	ScopeVIP        FeatureScope = "vip"
	ScopeAll        FeatureScope = "all"

	ChatPrivate FeatureScope = "private"
	ChatGroup   FeatureScope = "group"
)

// AllScopes lists every role scope for iteration / display.
var AllScopes = []FeatureScope{ScopeOwner, ScopeAdmin, ScopeEnterprise, ScopePremium, ScopeVIP, ScopeAll}

// FeatureKey is the canonical list of switchable bot features.
var FeatureKeys = []string{
	"autoread", "antibot", "viewonce", "antidelete",
	"self", "antispam", "antilink", "antitoxic", "welcome",
}

// FeatureEnabled reports whether a feature is enabled for the given role and
// chat scope. Defaults are conservative: built-in safety features default to
// enabled for owner/admin; user-facing catchers default to enabled for everyone.
// Configuration overrides come from the feature_flags table.
func (a *App) FeatureEnabled(feature string, role FeatureScope, chat FeatureScope) bool {
	if a == nil {
		return false
	}
	feature = strings.ToLower(strings.TrimSpace(feature))
	if feature == "" {
		return false
	}
	// Owner bypass: owners always see enabled features regardless of scope.
	if role == ScopeOwner {
		if v, ok := a.featureRaw(feature, ScopeOwner, chat); ok {
			return v
		}
		if v, ok := a.featureRaw(feature, ScopeAll, chat); ok {
			return v
		}
		return featureDefault(feature)
	}
	// Walk the role ladder: explicit role flag, else fall back to "all".
	if v, ok := a.featureRaw(feature, role, chat); ok {
		return v
	}
	if v, ok := a.featureRaw(feature, ScopeAll, chat); ok {
		return v
	}
	return featureDefault(feature)
}

// featureRaw reads one (feature, role, chat) cell. Returns (value, found).
func (a *App) featureRaw(feature string, role, chat FeatureScope) (bool, bool) {
	if a == nil || a.DB == nil {
		return false, false
	}
	var v string
	err := a.DB.QueryRow(
		`SELECT value FROM feature_flags WHERE feature=? AND role=? AND chat=?`,
		feature, string(role), string(chat),
	).Scan(&v)
	if err == sql.ErrNoRows {
		return false, false
	}
	if err != nil {
		return false, false
	}
	return boolFromString(v), true
}

// SetFeatureFlag upserts a (feature, role, chat) cell.
func (a *App) SetFeatureFlag(feature string, role, chat FeatureScope, enabled bool) error {
	if a == nil || a.DB == nil {
		return fmt.Errorf("database tidak tersedia")
	}
	feature = strings.ToLower(strings.TrimSpace(feature))
	role = FeatureScope(strings.ToLower(strings.TrimSpace(string(role))))
	chat = FeatureScope(strings.ToLower(strings.TrimSpace(string(chat))))
	if feature == "" || role == "" || chat == "" {
		return fmt.Errorf("feature/role/chat kosong")
	}
	val := "0"
	if enabled {
		val = "1"
	}
	_, err := a.DB.Exec(
		`INSERT INTO feature_flags(feature,role,chat,value,updated_at) VALUES(?,?,?,?,CURRENT_TIMESTAMP)
		 ON CONFLICT(feature,role,chat) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP`,
		feature, string(role), string(chat), val,
	)
	if err == nil {
		a.logf("CONFIG", "feature %s %s/%s=%s", feature, role, chat, val)
	}
	return err
}

// FeatureFlagsDump returns every stored flag for the dashboard / config panel.
func (a *App) FeatureFlagsDump() []map[string]string {
	out := []map[string]string{}
	if a == nil || a.DB == nil {
		return out
	}
	rows, err := a.DB.Query(`SELECT feature,role,chat,value,updated_at FROM feature_flags ORDER BY feature,role,chat`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var f, r, c, v, t string
		if rows.Scan(&f, &r, &c, &v, &t) == nil {
			out = append(out, map[string]string{"feature": f, "role": r, "chat": c, "value": v, "updated_at": t})
		}
	}
	return out
}

// featureDefault returns the conservative default for a feature when no DB
// override exists. Safety features (antidelete, viewonce, antibot) default ON
// for everyone; user-toggled features (autoread, self) default OFF.
func featureDefault(feature string) bool {
	switch feature {
	case "antidelete", "viewonce", "antibot", "antispam", "welcome":
		return true
	case "autoread", "self", "antilink", "antitoxic":
		return false
	}
	return true
}

// AntibotEnabled reports whether the anti-bot filter is on for the caller.
// When enabled, the bot drops messages that look like scripted bot traffic
// (high-frequency same text from a single user, obvious bot tokens).
func (a *App) AntibotEnabled(role FeatureScope, chat FeatureScope) bool {
	return a.FeatureEnabled("antibot", role, chat)
}

// AntideleteEnabled reports whether the anti-delete catcher is on.
func (a *App) AntideleteEnabled(role FeatureScope, chat FeatureScope) bool {
	return a.FeatureEnabled("antidelete", role, chat)
}

// EnsureFeatureSchema creates the feature_flags table if missing.
func EnsureFeatureSchema(db *sql.DB) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS feature_flags(
		feature TEXT NOT NULL,
		role TEXT NOT NULL,
		chat TEXT NOT NULL,
		value TEXT NOT NULL DEFAULT '1',
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY(feature, role, chat)
	)`)
	return err
}

func boolFromString(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true" || s == "on" || s == "yes"
}
