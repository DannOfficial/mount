package service

import (
        "encoding/json"
        "fmt"
        "mountstore/internal/config"
        "mountstore/internal/domain"
        "mountstore/internal/repository"
        "strconv"
        "strings"
        "time"
)

type SettingsService struct {
        repo *repository.Repository
        cfg  *config.Config
}

func NewSettingsService(repo *repository.Repository, cfg *config.Config) *SettingsService {
        return &SettingsService{repo: repo, cfg: cfg}
}
func (s *SettingsService) All() ([]domain.Setting, error) {
        return s.repo.AllSettings()
}
func (s *SettingsService) Map() (map[string]interface{}, error) {
        settings, err := s.repo.AllSettings()
        if err != nil {
                return nil, err
        }
        result := make(map[string]interface{}, len(settings))
        googleLoginEnabled := true
        googleID := strings.TrimSpace(s.cfg.GoogleClientID)
        googleSecret := strings.TrimSpace(s.cfg.GoogleClientSecret)
        turnstileSite := strings.TrimSpace(s.cfg.TurnstileSiteKey)
        for _, setting := range settings {
                var value interface{}
                if err := json.Unmarshal([]byte(setting.Value), &value); err != nil {
                        result[setting.Key] = setting.Value
                        continue
                }
                result[setting.Key] = value
                switch setting.Key {
                case "google_login_enabled":
                        googleLoginEnabled, _ = value.(bool)
                case "google_client_id":
                        if str, ok := value.(string); ok && strings.TrimSpace(str) != "" {
                                googleID = strings.TrimSpace(str)
                        }
                case "google_client_secret":
                        if str, ok := value.(string); ok && strings.TrimSpace(str) != "" {
                                googleSecret = strings.TrimSpace(str)
                        }
                case "turnstile_site_key":
                        if str, ok := value.(string); ok && strings.TrimSpace(str) != "" {
                                turnstileSite = strings.TrimSpace(str)
                        }
                }
        }
        result["turnstile_site_key"] = turnstileSite
        result["google_login_available"] = googleID != "" && googleSecret != "" && googleLoginEnabled
        qrisString := ""
        if raw, ok := result["qris_v2_string"].(string); ok {
                qrisString = strings.TrimSpace(raw)
        }
        result["payment_configured"] = s.cfg.PaymentMode != "disabled" && qrisString != ""
        return result, nil
}
func (s *SettingsService) effective(key, fallback string) string {
        value := strings.TrimSpace(s.String(key, ""))
        if value != "" {
                return value
        }
        return fallback
}
func (s *SettingsService) TurnstileSiteKey() string {
        return s.effective("turnstile_site_key", s.cfg.TurnstileSiteKey)
}
func (s *SettingsService) TurnstileSecretKey() string {
        return s.effective("turnstile_secret_key", s.cfg.TurnstileSecretKey)
}
func (s *SettingsService) TurnstileExpectedHost() string {
        return s.effective("turnstile_expected_host", s.cfg.TurnstileExpectedHost)
}
func (s *SettingsService) GoogleClientID() string {
        return s.effective("google_client_id", s.cfg.GoogleClientID)
}
func (s *SettingsService) GoogleClientSecret() string {
        return s.effective("google_client_secret", s.cfg.GoogleClientSecret)
}
func (s *SettingsService) GoogleRedirectURL() string {
        return s.effective("google_redirect_url", s.cfg.GoogleRedirectURL)
}
func (s *SettingsService) GoogleLoginEnabled() bool {
        return s.GoogleClientID() != "" && s.GoogleClientSecret() != "" && s.Bool("google_login_enabled", true)
}
func (s *SettingsService) MapValue(key string) interface{} {
        values, _ := s.Map()
        return values[key]
}
func (s *SettingsService) String(key, fallback string) string {
        values, err := s.Map()
        if err != nil {
                return fallback
        }
        value, ok := values[key]
        if !ok {
                return fallback
        }
        switch typed := value.(type) {
        case string:
                return typed
        case float64:
                return strconv.FormatFloat(typed, 'f', -1, 64)
        case bool:
                return strconv.FormatBool(typed)
        default:
                return fallback
        }
}
func (s *SettingsService) Bool(key string, fallback bool) bool {
        values, err := s.Map()
        if err != nil {
                return fallback
        }
        value, ok := values[key]
        if !ok {
                return fallback
        }
        if typed, ok := value.(bool); ok {
                return typed
        }
        if typed, ok := value.(string); ok {
                switch strings.ToLower(strings.TrimSpace(typed)) {
                case "true", "1", "on", "yes":
                        return true
                case "false", "0", "off", "no":
                        return false
                }
        }
        return fallback
}
func (s *SettingsService) Int(key string, fallback int) int {
        values, err := s.Map()
        if err != nil {
                return fallback
        }
        switch value := values[key].(type) {
        case float64:
                return int(value)
        case string:
                parsed, err := strconv.Atoi(value)
                if err == nil {
                        return parsed
                }
        }
        return fallback
}

var editableCategories = map[string]bool{
        "general": true, "website": true, "auth": true, "business": true,
        "payment": true, "branding": true, "security": true,
}

var knownSettingKeys = map[string]string{
        "google_client_id":        "auth",
        "google_client_secret":    "auth",
        "google_redirect_url":     "auth",
        "turnstile_site_key":      "security",
        "turnstile_secret_key":    "security",
        "turnstile_expected_host": "security",
        "bot_runtime_enabled":     "general",
        // Gateway pembayaran tambahan (disetel dari panel admin, bukan .env)
        "casaku_license_key":        "payment",
        "casaku_webhook_secret":     "payment",
        "casaku_qr_id":              "payment",
        "casaku_package_ids":        "payment",
        "casaku_ewallet_account_id": "payment",
        "casaku_base_url":           "payment",
        "dongtube_api_key":          "payment",
        "dongtube_base_url":         "payment",
}

var panelSecretKeys = map[string]bool{
        "google_client_secret":  true,
        "turnstile_secret_key":  true,
        "casaku_webhook_secret": true,
        "dongtube_api_key":      true,
        "qris_webhook_secret":   true,
}

func (s *SettingsService) Set(key string, value interface{}) error {
        key = strings.TrimSpace(key)
        if key == "" || len(key) > 120 || strings.ContainsAny(key, "\r\n\t") {
                return fmt.Errorf("invalid setting key")
        }
        settings, err := s.repo.AllSettings()
        if err != nil {
                return err
        }
        category := ""
        for _, setting := range settings {
                if setting.Key == key {
                        category = setting.Category
                        break
                }
        }
        if category == "" {
                known, ok := knownSettingKeys[key]
                if !ok {
                        return fmt.Errorf("setting is not editable")
                }
                category = known
        }
        if !editableCategories[category] {
                return fmt.Errorf("setting is not editable")
        }
        if !panelSecretKeys[key] && (strings.Contains(strings.ToLower(key), "secret") || strings.Contains(strings.ToLower(key), "password") || strings.Contains(strings.ToLower(key), "api_key")) {
                return fmt.Errorf("secrets must be configured through environment variables")
        }
        encoded, err := json.Marshal(value)
        if err != nil {
                return fmt.Errorf("invalid setting value: %w", err)
        }
        return s.repo.SaveSetting(&domain.Setting{Key: key, Value: string(encoded), Category: category, UpdatedAt: time.Now().UTC()})
}
