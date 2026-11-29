package bot
import (
        "context"
        _ "github.com/glebarez/go-sqlite"
        "mountstore/internal/bot/bridge"
        botcore "mountstore/internal/bot/core"
        "os"
        "strings"
        "time"
)
type Options struct {
        Name              string
        Prefix            string
        Timezone          string
        AuthMode          string
        PhoneNumber       string
        OwnerNumbers      []string
        AdminNumbers      []string
        Currency          string
        BotDBPath         string
        WADBPath          string
        StoreDBPath       string
        AutoReconnect     bool
        AutoRead          bool
        DownloaderEnabled bool
        MaxFileMB         int
        Enabled           bool
}
func OptionsFromEnv(storeDBPath string) Options {
        return Options{
                Name:              envOr("BOT_NAME", "Mount Store"),
                Prefix:            envOr("BOT_PREFIX", "^[./!#$%&?]"),
                Timezone:          envOr("BOT_TIMEZONE", "Asia/Jakarta"),
                AuthMode:          strings.ToLower(envOr("BOT_AUTH_MODE", "pairing")),
                PhoneNumber:       envOr("BOT_PHONE_NUMBER", ""),
                OwnerNumbers:      envCSV("BOT_OWNER_NUMBERS"),
                AdminNumbers:      envCSV("BOT_ADMIN_NUMBERS"),
                Currency:          envOr("BOT_CURRENCY", "IDR"),
                BotDBPath:         envOr("BOT_DB", "storage/bot.db"),
                WADBPath:          envOr("BOT_WA_DB", "storage/whatsapp.db"),
                StoreDBPath:       storeDBPath,
                AutoReconnect:     envBool("BOT_AUTO_RECONNECT", true),
                AutoRead:          envBool("BOT_AUTOREAD", false),
                DownloaderEnabled: envBool("BOT_DOWNLOADER_ENABLED", false),
                MaxFileMB:         envInt("BOT_MAX_FILE_MB", 20),
                Enabled:           envBool("BOT_ENABLED", true),
        }
}
func retryLoop(ctx context.Context, connect func() error, br *bridge.Bridge) {
        backoff := 15 * time.Second
        for {
                select {
                case <-ctx.Done():
                        return
                case <-time.After(backoff):
                }
                if err := connect(); err == nil {
                        return
                } else {
                        br.SetStatus(func(s *bridge.Status) { s.LastError = err.Error() })
                        if backoff < 2*time.Minute {
                                backoff *= 2
                        }
                }
        }
}
func statusLoop(ctx context.Context, app *botcore.App, br *bridge.Bridge, phone string) {
        ticker := time.NewTicker(5 * time.Second)
        defer ticker.Stop()
        wasConnected := false
        for {
                select {
                case <-ctx.Done():
                        return
                case <-ticker.C:
                        connected := app.WA != nil && app.WA.IsConnected()
                        commands := len(app.Registry.List())
                        br.SetStatus(func(s *bridge.Status) {
                                s.Connected = connected
                                s.Commands = commands
                                if connected {
                                        s.Phone = phone
                                        s.LastError = ""
                                }
                                if pairing := app.LastPairing(); pairing != nil {
                                        if time.Since(pairing.ExpiresAt) < 0 {
                                                s.PairingCode = pairing.Code
                                                s.PairingKind = pairing.Kind
                                        } else if !connected {
                                                s.PairingCode = "(kedaluwarsa — restart untuk kode baru)"
                                        }
                                }
                                s.LastChecked = time.Now()
                        })
                        if connected && !wasConnected {
                                br.NotifyBotOnline(app.Name, phone, commands, time.Now())
                        }
                        wasConnected = connected
                }
        }
}
func syncAdminNumbers(br *bridge.Bridge) {
        if br == nil {
                return
        }
        numbers := br.SettingsAdminNumbers()
        if len(numbers) > 0 {
                br.SetExtraAdmins(numbers)
        }
}
func adminNumbersLoop(ctx context.Context, br *bridge.Bridge) {
        ticker := time.NewTicker(60 * time.Second)
        defer ticker.Stop()
        for {
                select {
                case <-ctx.Done():
                        return
                case <-ticker.C:
                        syncAdminNumbers(br)
                        if enabled, ok := br.SettingsNotifications(); ok {
                                br.SetNotifications(enabled)
                        }
                }
        }
}
func envOr(key, fallback string) string {
        if v := strings.TrimSpace(os.Getenv(key)); v != "" {
                return v
        }
        return fallback
}
func envBool(key string, fallback bool) bool {
        switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
        case "1", "true", "yes", "on":
                return true
        case "0", "false", "no", "off":
                return false
        }
        return fallback
}
func envInt(key string, fallback int) int {
        v := strings.TrimSpace(os.Getenv(key))
        if v == "" {
                return fallback
        }
        n := 0
        for _, r := range v {
                if r < '0' || r > '9' {
                        return fallback
                }
                n = n*10 + int(r-'0')
        }
        if n <= 0 {
                return fallback
        }
        return n
}
func envCSV(key string) []string {
        raw := strings.TrimSpace(os.Getenv(key))
        if raw == "" {
                return nil
        }
        var out []string
        for _, part := range strings.Split(raw, ",") {
                if part = strings.TrimSpace(part); part != "" {
                        out = append(out, part)
                }
        }
        return out
}
