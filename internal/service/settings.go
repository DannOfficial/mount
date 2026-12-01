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
        for _, setting := range settings {
                var value interface{}
                if err := json.Unmarshal([]byte(setting.Value), &value); err != nil {
                        result[setting.Key] = setting.Value
                        continue
                }
                result[setting.Key] = value
                if setting.Key == "google_login_enabled" {
                        googleLoginEnabled, _ = value.(bool)
                }
        }
        result["turnstile_site_key"] = s.cfg.TurnstileSiteKey
        result["google_login_available"] = s.cfg.GoogleClientID != "" && s.cfg.GoogleClientSecret != "" && s.cfg.GoogleRedirectURL != "" && googleLoginEnabled
        qrisString := ""
        if raw, ok := result["qris_v2_string"].(string); ok {
                qrisString = strings.TrimSpace(raw)
        }
        result["payment_configured"] = s.cfg.PaymentMode != "disabled" && qrisString != ""
        return result, nil
}
func (s *SettingsService) GoogleLoginEnabled() bool {
        return s.cfg.GoogleClientID != "" && s.cfg.GoogleClientSecret != "" && s.cfg.GoogleRedirectURL != "" && s.Bool("google_login_enabled", true)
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
        if category == "" || !editableCategories[category] {
                return fmt.Errorf("setting is not editable")
        }
        if strings.Contains(strings.ToLower(key), "secret") || strings.Contains(strings.ToLower(key), "password") || strings.Contains(strings.ToLower(key), "api_key") {
                return fmt.Errorf("secrets must be configured through environment variables")
        }
        encoded, err := json.Marshal(value)
        if err != nil {
                return fmt.Errorf("invalid setting value: %w", err)
        }
        return s.repo.SaveSetting(&domain.Setting{Key: key, Value: string(encoded), Category: category, UpdatedAt: time.Now().UTC()})
}
