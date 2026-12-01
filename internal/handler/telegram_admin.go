package handler

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"mountstore/internal/bot/telegram"
	"mountstore/internal/middleware"
)

// TelegramControl kontrak Control Center ke bot Telegram (tanpa ketergantungan
// langsung pada implementasi manajer).
type TelegramControl interface {
	Start() error
	Stop() error
	Restart() error
	RuntimeStatus() telegram.Status
	HasToken() bool
	Enabled() bool
	SetEnabled(enabled bool)
	SetOwnerID(id int64)
	SetAdminIDs(ids []int64)
	OwnerID() int64
	AdminIDs() []int64
	RecentLogs(limit int) []telegram.LogEntry
	Notify(text string)
}

func (h *Handler) SetTelegramManager(m TelegramControl) {
	h.tgManager = m
}

// telegramPageData mengumpulkan data kartu Bot Telegram untuk /admin/bot.
func (h *Handler) telegramPageData() (telegram.Status, []telegram.LogEntry) {
	var status telegram.Status
	var logs []telegram.LogEntry
	if h.tgManager != nil {
		status = h.tgManager.RuntimeStatus()
		logs = h.tgManager.RecentLogs(40)
	}
	return status, logs
}

// adminTelegramSave menyimpan Owner/Admin Chat ID + flag aktif.
func (h *Handler) adminTelegramSave(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	if err := c.Request.ParseForm(); err != nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("form tidak valid"))
		return
	}
	if h.tgManager == nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("manager Telegram tidak tersedia"))
		return
	}
	ownerID := parseTelegramID(c.PostForm("telegram_owner_id"))
	if ownerID <= 0 {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("Owner Chat ID tidak valid (angka, contoh 123456789)"))
		return
	}
	adminIDs := make([]int64, 0, 4)
	for _, part := range strings.FieldsFunc(c.PostForm("telegram_admin_ids"), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if id := parseTelegramID(strings.TrimSpace(part)); id > 0 {
			adminIDs = append(adminIDs, id)
		}
	}
	h.tgManager.SetOwnerID(ownerID)
	h.tgManager.SetAdminIDs(adminIDs)
	enabled := c.PostForm("telegram_enabled") == "on"
	h.tgManager.SetEnabled(enabled)
	if enabled && !h.tgManager.RuntimeStatus().Running {
		if err := h.tgManager.Start(); err != nil && !strings.Contains(err.Error(), "sudah berjalan") {
			h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
			return
		}
	}
	h.admin.Audit(admin.ID, "bot.telegram", "bot", "telegram", fmt.Sprintf("owner:%d admin:%d enabled:%t", ownerID, len(adminIDs), enabled), middleware.ClientIP(c))
	h.redirect(c, "/admin/bot?success=Pengaturan+Bot+Telegram+tersimpan")
}

// adminTelegramControl start/stop/restart bot Telegram.
func (h *Handler) adminTelegramControl(c *gin.Context, action string) {
	admin := middleware.CurrentUser(c)
	if h.tgManager == nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("manager Telegram tidak tersedia"))
		return
	}
	if action == "start" || action == "restart" {
		h.tgManager.SetEnabled(true)
	}
	var err error
	switch action {
	case "start":
		err = h.tgManager.Start()
	case "stop":
		err = h.tgManager.Stop()
		h.tgManager.SetEnabled(false)
	case "restart":
		err = h.tgManager.Restart()
	default:
		h.redirect(c, "/admin/bot?error=Aksi+tidak+dikenal")
		return
	}
	if err != nil && !strings.Contains(err.Error(), "sudah berjalan") {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
		return
	}
	h.admin.Audit(admin.ID, "bot.telegram_"+action, "bot", "", "", middleware.ClientIP(c))
	suffix := map[string]string{"start": "dijalankan", "stop": "dihentikan", "restart": "direstart"}[action]
	h.redirect(c, "/admin/bot?success=Bot+Telegram+"+suffix)
}

// adminTelegramTest mengirim pesan uji ke owner Telegram.
func (h *Handler) adminTelegramTest(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	if h.tgManager == nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("manager Telegram tidak tersedia"))
		return
	}
	if h.tgManager.OwnerID() <= 0 {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("Owner Chat ID belum diisi — kirim /id ke bot lalu simpan ID-nya"))
		return
	}
	h.tgManager.Notify("<b>MOUNT STORE</b>\nPesan uji dari Control Center. Bot Telegram aktif dan siap menerima notifikasi realtime.")
	h.admin.Audit(admin.ID, "bot.telegram_test", "bot", "", "", middleware.ClientIP(c))
	h.redirect(c, "/admin/bot?success=Pesan+uji+Telegram+terkirim+ke+owner")
}

func parseTelegramID(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}
