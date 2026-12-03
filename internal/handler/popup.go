package handler

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"mountstore/internal/middleware"
	"mountstore/internal/service"
)

// PopupView adalah data popup yang aman untuk template storefront. Dihasilkan
// hanya bila konfigurasi popup memenuhi syarat tayang untuk request ini.
type PopupView struct {
	CampaignID      string
	Title           string
	Description     string
	ImageURL        string
	ButtonText      string
	ButtonURL       string
	BackgroundColor string
	TextColor       string
	Layout          string
	ImagePosition   string
	Width           int
	ShowCloseButton bool
	Frequency       string
	HasImage        bool
}

// popupWIBLocation memakai zona WIB sesuai konvensi konten toko.
func popupWIBLocation() *time.Location {
	wib, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return wib
}

func isMobileUserAgent(ua string) bool {
	ua = strings.ToLower(ua)
	for _, marker := range []string{"mobile", "android", "iphone", "ipod", "windows phone"} {
		if strings.Contains(ua, marker) {
			return true
		}
	}
	return false
}

// popupViewFor membangun PopupView untuk request ini, atau nil bila popup
// tidak memenuhi syarat (halaman admin, jadwal, audiens, perangkat).
func (h *Handler) popupViewFor(c *gin.Context, pageClass string) *PopupView {
	if pageClass == "admin-page" {
		return nil
	}
	cfg := h.settings.LoginPopupConfig()
	if !cfg.Enabled || cfg.CampaignID == "" {
		return nil
	}
	now := time.Now().In(popupWIBLocation())
	if cfg.StartsAt != "" {
		if start, err := time.ParseInLocation("2006-01-02 15:04", cfg.StartsAt, popupWIBLocation()); err != nil || now.Before(start) {
			return nil
		}
	}
	if cfg.EndsAt != "" {
		if end, err := time.ParseInLocation("2006-01-02 15:04", cfg.EndsAt, popupWIBLocation()); err != nil || now.After(end) {
			return nil
		}
	}
	user := middleware.CurrentUser(c)
	switch cfg.Audience {
	case "logged_in":
		if user == nil {
			return nil
		}
	case "guest":
		if user != nil {
			return nil
		}
	}
	mobile := isMobileUserAgent(c.Request.UserAgent())
	if mobile && !cfg.ShowOnMobile {
		return nil
	}
	if !mobile && !cfg.ShowOnDesktop {
		return nil
	}
	view := &PopupView{
		CampaignID:      cfg.CampaignID,
		Title:           cfg.Title,
		Description:     cfg.Description,
		ButtonText:      cfg.ButtonText,
		ButtonURL:       cfg.ButtonURL,
		BackgroundColor: cfg.BackgroundColor,
		TextColor:       cfg.TextColor,
		Layout:          cfg.Layout,
		ImagePosition:   cfg.ImagePosition,
		Width:           cfg.Width,
		ShowCloseButton: cfg.ShowCloseButton,
		Frequency:       cfg.Frequency,
	}
	if cfg.BannerID != "" {
		if banner, err := h.repo.FindBanner(cfg.BannerID); err == nil && banner != nil && banner.Active {
			view.ImageURL = banner.ImageURL
			view.HasImage = true
		}
		// Banner tidak ada/nonaktif → popup tetap tayang tanpa gambar (fallback aman).
	}
	if view.Title == "" && !view.HasImage && view.Description == "" {
		return nil
	}
	return view
}

// adminSettingsPopup menampilkan form konfigurasi popup di Pengaturan.
// (Form sendiri dirender oleh bagian section-popup di settings.html;
// data konfigurasi + daftar banner diinjeksi lewat render data.)

// pageClassValue membaca PageClass dari render data dengan aman.
func pageClassValue(data pageData) string {
	value, _ := data["PageClass"].(string)
	return value
}

// smtpConfigured melaporkan apakah SMTP siap kirim (username+password+from).
func (h *Handler) smtpConfigured() bool {
	return h.cfg.SMTPEnabled
}

// adminSettingsPopupSave memvalidasi dan menyimpan konfigurasi popup.
func (h *Handler) adminSettingsPopupSave(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	input := service.PopupInput{
		Enabled:         formBool(c, "popup_enabled"),
		Title:           c.PostForm("popup_title"),
		Description:     c.PostForm("popup_description"),
		BannerID:        c.PostForm("popup_banner_id"),
		ButtonText:      c.PostForm("popup_button_text"),
		ButtonURL:       c.PostForm("popup_button_url"),
		BackgroundColor: c.PostForm("popup_background_color"),
		TextColor:       c.PostForm("popup_text_color"),
		Layout:          c.PostForm("popup_layout"),
		ImagePosition:   c.PostForm("popup_image_position"),
		Width:           formInt(c, "popup_width", 440),
		Priority:        formInt(c, "popup_priority", 0),
		StartsAt:        strings.Replace(c.PostForm("popup_starts_at"), "T", " ", 1),
		EndsAt:          strings.Replace(c.PostForm("popup_ends_at"), "T", " ", 1),
		Frequency:       c.PostForm("popup_frequency"),
		Audience:        c.PostForm("popup_audience"),
		ShowOnMobile:    formBool(c, "popup_show_mobile"),
		ShowOnDesktop:   formBool(c, "popup_show_desktop"),
		ShowCloseButton: formBool(c, "popup_show_close"),
	}
	if err := h.settings.SaveLoginPopupConfig(input); err != nil {
		h.redirect(c, "/admin/settings?error="+url.QueryEscape(err.Error())+"#section-popup")
		return
	}
	h.admin.Audit(admin.ID, "popup.save", "settings", "login_popup_config", "", middleware.ClientIP(c))
	h.redirect(c, "/admin/settings?success="+url.QueryEscape("Konfigurasi popup tersimpan")+"#section-popup")
}

// adminSettingsPopupResetCampaign memaksa campaign baru agar pelanggan yang
// sudah menutup popup lama tetap melihat popup lagi.
func (h *Handler) adminSettingsPopupResetCampaign(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	if err := h.settings.ResetPopupCampaign(); err != nil {
		h.redirect(c, "/admin/settings?error="+url.QueryEscape(err.Error())+"#section-popup")
		return
	}
	h.admin.Audit(admin.ID, "popup.campaign_reset", "settings", "login_popup_config", "", middleware.ClientIP(c))
	h.redirect(c, "/admin/settings?success="+url.QueryEscape(fmt.Sprintf("Campaign popup baru dibuat — popup akan tampil lagi untuk semua pelanggan"))+"#section-popup")
}
