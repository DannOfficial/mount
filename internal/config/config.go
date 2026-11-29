package config

import (
        "fmt"
        "net"
        "os"
        "sort"
        "strconv"
        "strings"

        "github.com/joho/godotenv"
)

type Config struct {
        AppEnv         string
        AppURL         string
        AppSecret      string
        Port           int
        DBPath         string
        TrustProxy     bool
        TrustedProxies []string

        AdminEmail    string
        AdminPassword string
        AdminName     string

        GoogleClientID     string
        GoogleClientSecret string
        GoogleRedirectURL  string

        SMTPHost      string
        SMTPPort      int
        SMTPUsername  string
        SMTPPassword  string
        SMTPFromEmail string
        SMTPFromName  string
        SMTPEnabled   bool

        DigiflazzUsername      string
        DigiflazzAPIKey        string
        DigiflazzBaseURL       string
        DigiflazzWebhookSecret string

        MiracleAPIKey  string
        MiracleBaseURL string

        KaseraAPIKey        string
        KaseraBaseURL       string
        KaseraWebhookSecret string
        PaymentMode         string

        TurnstileSiteKey      string
        TurnstileSecretKey    string
        TurnstileExpectedHost string

        WorkerIntervalSeconds int
        SyncIntervalMinutes   int
}

// Load membaca konfigurasi dari environment. Urutan prioritas:
//  1. variabel lingkungan proses yang sudah terisi (dashboard Vercel,
//     systemd, docker, dll.),
//  2. berkas .env di direktori kerja (mode server),
//  3. envDefaults — isi .env yang tertanam di binary (go:embed) agar
//     serverless yang tidak membawa berkas .env tetap mendapat
//     APP_SECRET/GOOGLE_*/TURNSTILE_*.
func Load(envDefaults ...string) (Config, error) {
        _ = godotenv.Load()
        for _, defaults := range envDefaults {
                applyEmbeddedEnv(defaults)
        }
        c := Config{
                AppEnv:                 env("APP_ENV", "development"),
                AppURL:                 env("APP_URL", "http://localhost:8080"),
                AppSecret:              env("APP_SECRET", ""),
                Port:                   intEnv("PORT", 8080),
                DBPath:                 env("DB_PATH", "./storage/mount_store.db"),
                AdminEmail:             env("ADMIN_EMAIL", ""),
                AdminPassword:          env("ADMIN_PASSWORD", ""),
                AdminName:              env("ADMIN_NAME", "Mount Administrator"),
                GoogleClientID:         env("GOOGLE_CLIENT_ID", ""),
                GoogleClientSecret:     env("GOOGLE_CLIENT_SECRET", ""),
                GoogleRedirectURL:      env("GOOGLE_REDIRECT_URL", ""),
                SMTPHost:               env("SMTP_HOST", "smtp.gmail.com"),
                SMTPUsername:           env("SMTP_USERNAME", ""),
                SMTPPassword:           env("SMTP_PASSWORD", ""),
                SMTPFromEmail:          env("SMTP_FROM_EMAIL", ""),
                SMTPFromName:           env("SMTP_FROM_NAME", "MOUNT STORE"),
                DigiflazzUsername:      env("DIGIFLAZZ_USERNAME", ""),
                DigiflazzAPIKey:        env("DIGIFLAZZ_API_KEY", ""),
                DigiflazzBaseURL:       env("DIGIFLAZZ_BASE_URL", "https://api.digiflazz.com/v1"),
                DigiflazzWebhookSecret: env("DIGIFLAZZ_WEBHOOK_SECRET", ""),
                MiracleAPIKey:          env("MIRACLE_GAMING_API_KEY", ""),
                MiracleBaseURL:         env("MIRACLE_GAMING_BASE_URL", ""),
                KaseraAPIKey:           env("KASERA_API_KEY", ""),
                KaseraBaseURL:          env("KASERA_BASE_URL", ""),
                KaseraWebhookSecret:    env("KASERA_WEBHOOK_SECRET", ""),
                PaymentMode:            strings.ToLower(env("PAYMENT_MODE", "disabled")),
                TurnstileSiteKey:       env("CLOUDFLARE_TURNSTILE_SITE_KEY", ""),
                TurnstileSecretKey:     env("CLOUDFLARE_TURNSTILE_SECRET_KEY", ""),
                TurnstileExpectedHost:  env("CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME", "localhost"),
                WorkerIntervalSeconds:  intEnv("WORKER_INTERVAL_SECONDS", 30),
                SyncIntervalMinutes:    intEnv("SYNC_INTERVAL_MINUTES", 60),
                TrustProxy:             boolEnv("TRUST_PROXY", false),
        }
        trustedProxies, err := parseTrustedProxyCIDRs(env("TRUSTED_PROXY_CIDRS", ""))
        if err != nil {
                return c, err
        }
        c.TrustedProxies = trustedProxies
        if c.TrustProxy != (len(c.TrustedProxies) > 0) {
                return c, fmt.Errorf("TRUST_PROXY dan TRUSTED_PROXY_CIDRS harus dikonfigurasi bersamaan")
        }
        c.SMTPPort = intEnv("SMTP_PORT", 587)
        c.SMTPEnabled = c.SMTPUsername != "" && c.SMTPPassword != "" && c.SMTPFromEmail != ""
        if c.PaymentMode != "disabled" && c.PaymentMode != "test" && c.PaymentMode != "live" {
                return c, fmt.Errorf("PAYMENT_MODE harus disabled, test, atau live")
        }
        if c.KaseraAPIKey != "" {
                if c.PaymentMode == "test" && !strings.HasPrefix(c.KaseraAPIKey, "kp_test_") {
                        return c, fmt.Errorf("KASERA_API_KEY harus menggunakan key test saat PAYMENT_MODE=test")
                }
                if c.PaymentMode == "live" && !strings.HasPrefix(c.KaseraAPIKey, "kp_live_") {
                        return c, fmt.Errorf("KASERA_API_KEY harus menggunakan key live saat PAYMENT_MODE=live")
                }
        }
        if c.AppEnv == "production" {
                if len(c.AppSecret) < 32 {
                        return c, fmt.Errorf("APP_SECRET minimal 32 karakter pada production")
                }
        }
        return c, nil
}

func parseTrustedProxyCIDRs(value string) ([]string, error) {
        if strings.TrimSpace(value) == "" {
                return nil, nil
        }
        seen := make(map[string]bool)
        var proxies []string
        for _, entry := range strings.Split(value, ",") {
                _, network, err := net.ParseCIDR(strings.TrimSpace(entry))
                if err != nil {
                        return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS memuat CIDR tidak valid")
                }
                ones, _ := network.Mask.Size()
                ip := network.IP
                if ones == 0 || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
                        return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS harus membatasi alamat reverse proxy")
                }
                canonical := network.String()
                if !seen[canonical] {
                        proxies = append(proxies, canonical)
                        seen[canonical] = true
                }
        }
        return proxies, nil
}

// applyEmbeddedEnv mengisi variabel lingkungan yang masih kosong dari
// isi .env yang tertanam. Variabel yang sudah ada tidak pernah
// ditimpa, sehingga konfigurasi dashboard selalu menang.
func applyEmbeddedEnv(contents string) {
        if strings.TrimSpace(contents) == "" {
                return
        }
        values, err := godotenv.Unmarshal(contents)
        if err != nil {
                return
        }
        keys := make([]string, 0, len(values))
        for key := range values {
                keys = append(keys, key)
        }
        sort.Strings(keys)
        for _, key := range keys {
                if strings.TrimSpace(os.Getenv(key)) == "" && values[key] != "" {
                        _ = os.Setenv(key, values[key])
                }
        }
}

func env(key, fallback string) string {
        if value := strings.TrimSpace(os.Getenv(key)); value != "" {
                return value
        }
        return fallback
}

func intEnv(key string, fallback int) int {
        value, err := strconv.Atoi(os.Getenv(key))
        if err != nil || value <= 0 {
                return fallback
        }
        return value
}

func boolEnv(key string, fallback bool) bool {
        value, err := strconv.ParseBool(os.Getenv(key))
        if err != nil {
                return fallback
        }
        return value
}
