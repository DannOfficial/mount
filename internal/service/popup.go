package service

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// PopupConfig adalah konfigurasi dialog promosi website yang dikelola dari
// Control Center. Gambar popup direferensikan dari tabel banners (Banner
// Studio) melalui BannerID — tidak ada penyimpanan gambar kedua.
type PopupConfig struct {
	CampaignID      string `json:"campaign_id"`
	Enabled         bool   `json:"enabled"`
	Title           string `json:"title"`
	Description     string `json:"description"`
	BannerID        string `json:"banner_id"`
	ButtonText      string `json:"button_text"`
	ButtonURL       string `json:"button_url"`
	BackgroundColor string `json:"background_color"`
	TextColor       string `json:"text_color"`
	Layout          string `json:"layout"`         // card | banner
	ImagePosition   string `json:"image_position"` // top | bottom
	Width           int    `json:"width"`          // 320-680 px
	Priority        int    `json:"priority"`
	StartsAt        string `json:"starts_at"` // WIB "2006-01-02 15:04", kosong = langsung
	EndsAt          string `json:"ends_at"`   // WIB, kosong = tanpa akhir
	Frequency       string `json:"frequency"` // session | daily | campaign | always | never
	Audience        string `json:"audience"`  // all | logged_in | guest
	ShowOnMobile    bool   `json:"show_on_mobile"`
	ShowOnDesktop   bool   `json:"show_on_desktop"`
	ShowCloseButton bool   `json:"show_close_button"`
}

var popupURLPattern = regexp.MustCompile(`^(https?://[^\s]+|/[^\s]*)$`)
var popupColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func defaultPopupConfig() PopupConfig {
	return PopupConfig{
		CampaignID: "", Enabled: false, Layout: "card", ImagePosition: "top",
		Width: 440, Frequency: "session", Audience: "logged_in",
		ShowOnMobile: true, ShowOnDesktop: true, ShowCloseButton: true,
		BackgroundColor: "#0d1326", TextColor: "#e7edfa", ButtonText: "Oke, Mengerti",
	}
}

// parsePopupConfig mengubah nilai mentah setting (JSON) menjadi PopupConfig.
func (s *SettingsService) parsePopupConfig() PopupConfig {
	cfg := defaultPopupConfig()
	values, err := s.Map()
	if err != nil {
		return cfg
	}
	raw, ok := values["login_popup_config"]
	if !ok {
		return cfg
	}
	blob, err := json.Marshal(raw)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(blob, &cfg)
	cfg.normalize()
	return cfg
}

func (c *PopupConfig) normalize() {
	if c.Layout != "card" && c.Layout != "banner" {
		c.Layout = "card"
	}
	if c.ImagePosition != "top" && c.ImagePosition != "bottom" {
		c.ImagePosition = "top"
	}
	switch c.Frequency {
	case "session", "daily", "campaign", "always", "never":
	default:
		c.Frequency = "session"
	}
	switch c.Audience {
	case "all", "logged_in", "guest":
	default:
		c.Audience = "logged_in"
	}
	if c.Width < 320 || c.Width > 680 {
		c.Width = 440
	}
	if c.BackgroundColor == "" || !popupColorPattern.MatchString(c.BackgroundColor) {
		c.BackgroundColor = "#0d1326"
	}
	if c.TextColor == "" || !popupColorPattern.MatchString(c.TextColor) {
		c.TextColor = "#e7edfa"
	}
}

// LoginPopupConfig mengembalikan konfigurasi popup aktif yang tersimpan di database.
func (s *SettingsService) LoginPopupConfig() PopupConfig {
	return s.parsePopupConfig()
}

// PopupInput berasal dari form Control Center.
type PopupInput struct {
	Enabled         bool
	Title           string
	Description     string
	BannerID        string
	ButtonText      string
	ButtonURL       string
	BackgroundColor string
	TextColor       string
	Layout          string
	ImagePosition   string
	Width           int
	Priority        int
	StartsAt        string
	EndsAt          string
	Frequency       string
	Audience        string
	ShowOnMobile    bool
	ShowOnDesktop   bool
	ShowCloseButton bool
}

func validatePopupSchedule(value, label string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if _, err := time.ParseInLocation("2006-01-02 15:04", value, popupWIB()); err != nil {
		return "", fmt.Errorf("format %s tidak valid (gunakan yyyy-mm-dd hh:mm WIB)", label)
	}
	return value, nil
}

func popupWIB() *time.Location {
	wib, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return wib
}

// SaveLoginPopupConfig memvalidasi dan menyimpan konfigurasi popup ke tabel settings.
func (s *SettingsService) SaveLoginPopupConfig(input PopupInput) error {
	cfg := defaultPopupConfig()
	cfg.Enabled = input.Enabled
	cfg.Title = strings.TrimSpace(input.Title)
	cfg.Description = strings.TrimSpace(input.Description)
	cfg.BannerID = strings.TrimSpace(input.BannerID)
	cfg.ButtonText = strings.TrimSpace(input.ButtonText)
	cfg.ButtonURL = strings.TrimSpace(input.ButtonURL)
	cfg.BackgroundColor = strings.TrimSpace(input.BackgroundColor)
	cfg.TextColor = strings.TrimSpace(input.TextColor)
	cfg.Layout = input.Layout
	cfg.ImagePosition = input.ImagePosition
	cfg.Width = input.Width
	cfg.Priority = input.Priority
	cfg.Frequency = input.Frequency
	cfg.Audience = input.Audience
	cfg.ShowOnMobile = input.ShowOnMobile
	cfg.ShowOnDesktop = input.ShowOnDesktop
	cfg.ShowCloseButton = input.ShowCloseButton

	if cfg.Enabled {
		if cfg.Title == "" && cfg.BannerID == "" {
			return fmt.Errorf("popup aktif wajib memiliki judul atau gambar banner")
		}
	}
	if len(cfg.Title) > 160 {
		return fmt.Errorf("judul popup maksimal 160 karakter")
	}
	if len(cfg.Description) > 600 {
		return fmt.Errorf("deskripsi popup maksimal 600 karakter")
	}
	if cfg.ButtonURL != "" && !popupURLPattern.MatchString(cfg.ButtonURL) {
		return fmt.Errorf("URL tombol harus http(s) atau path internal diawali /")
	}
	if cfg.ButtonText != "" && cfg.ButtonURL == "" {
		return fmt.Errorf("teks tombol diisi tanpa URL tujuan — isi URL tombol")
	}
	if cfg.BannerID != "" {
		banner, err := s.repo.FindBanner(cfg.BannerID)
		if err != nil || banner == nil {
			return fmt.Errorf("banner tidak ditemukan — pilih banner dari Banner Studio")
		}
	}
	startsAt, err := validatePopupSchedule(input.StartsAt, "tanggal mulai")
	if err != nil {
		return err
	}
	endsAt, err := validatePopupSchedule(input.EndsAt, "tanggal selesai")
	if err != nil {
		return err
	}
	if startsAt != "" && endsAt != "" {
		start, _ := time.ParseInLocation("2006-01-02 15:04", startsAt, popupWIB())
		end, _ := time.ParseInLocation("2006-01-02 15:04", endsAt, popupWIB())
		if !end.After(start) {
			return fmt.Errorf("tanggal selesai harus setelah tanggal mulai")
		}
	}
	cfg.StartsAt = startsAt
	cfg.EndsAt = endsAt
	cfg.normalize()

	// Campaign ID baru hanya dibuat saat campaign belum ada — perubahan konten
	// yang menonaktifkan/mengaktifkan kembali popup dianggap campaign sama
	// sampai admin menekan "Reset Campaign" (tombol khusus di form).
	if cfg.CampaignID == "" {
		cfg.CampaignID = newPopupCampaignID()
	}
	if input.Priority < 0 || input.Priority > 100 {
		return fmt.Errorf("prioritas popup harus 0-100")
	}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("konfigurasi popup tidak dapat diserialisasi")
	}
	return s.Set("login_popup_config", string(blob))
}

// ResetPopupCampaign menghasilkan campaign ID baru sehingga pelanggan yang
// sudah menutup popup lama tetap melihat campaign baru.
func (s *SettingsService) ResetPopupCampaign() error {
	cfg := s.parsePopupConfig()
	cfg.CampaignID = newPopupCampaignID()
	blob, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("konfigurasi popup tidak dapat diserialisasi")
	}
	return s.Set("login_popup_config", string(blob))
}

func newPopupCampaignID() string {
	return strings.ReplaceAll(strings.ToLower(uuid.NewString()), "-", "")[:16]
}
