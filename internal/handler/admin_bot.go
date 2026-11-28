package handler

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"mountstore/internal/bot/bridge"
	"mountstore/internal/middleware"
)

// adminBot menampilkan status & pengaturan bot WhatsApp terintegrasi:
// koneksi, kode pairing, daftar nomor admin penerima notifikasi, toggle
// notifikasi order, dan kirim pesan uji.
func (h *Handler) adminBot(c *gin.Context) {
	status := bridge.Status{}
	adminNumbers := ""
	notifications := true
	if h.botBridge != nil {
		status = h.botBridge.Snapshot()
		adminNumbers = strings.Join(h.botBridge.AdminNumbers(), ", ")
		notifications = h.botBridge.NotificationsEnabled()
	} else {
		status.Enabled = false
		status.LastError = "bridge bot tidak tersedia (BOT_ENABLED=false atau gagal membuka database)"
	}
	commandHelp := botCommandHelp()
	startedAtText, lastCheckedText := "", ""
	if !status.StartedAt.IsZero() {
		startedAtText = status.StartedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04")
	}
	if !status.LastChecked.IsZero() {
		lastCheckedText = status.LastChecked.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04")
	}
	h.render(c, "admin/bot.html", pageData{
		"Title":           "Bot WhatsApp",
		"PageClass":       "admin-page",
		"Status":          status,
		"AdminNumbers":    adminNumbers,
		"Notifications":   notifications,
		"Commands":        commandHelp,
		"StartedAtText":   startedAtText,
		"LastCheckedText": lastCheckedText,
	})
}

// adminBotSave menyimpan daftar nomor admin bot + toggle notifikasi order.
func (h *Handler) adminBotSave(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	if err := c.Request.ParseForm(); err != nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("form tidak valid"))
		return
	}
	raw := strings.Join(strings.Fields(c.PostForm("bot_admin_numbers")), ",")
	numbers := bridge.NormalizeNumbers(strings.Split(raw, ","))
	if raw != "" && len(numbers) == 0 {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("format nomor tidak valid (gunakan 62xxxxxxxxxx)"))
		return
	}
	if err := h.settings.Set("bot_admin_numbers", strings.Join(numbers, ",")); err != nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
		return
	}
	notifications := c.PostForm("bot_notifications") == "on"
	value := "false"
	if notifications {
		value = "true"
	}
	if err := h.settings.Set("bot_notifications", value); err != nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
		return
	}
	if h.botBridge != nil {
		h.botBridge.SetExtraAdmins(numbers)
		h.botBridge.SetNotifications(notifications)
	}
	h.admin.Audit(admin.ID, "bot.settings", "bot", "bot_admin_numbers", strings.Join(numbers, ","), middleware.ClientIP(c))
	h.redirect(c, "/admin/bot?success=1")
}

// adminBotTest mengirim pesan WhatsApp uji ke nomor yang diberikan admin.
func (h *Handler) adminBotTest(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	number := strings.TrimSpace(c.PostForm("number"))
	if h.botBridge == nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("bot belum aktif"))
		return
	}
	clean := bridge.NormalizeNumbers([]string{number})
	if len(clean) == 0 {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("nomor tidak valid"))
		return
	}
	if err := h.botBridge.TestMessage(clean[0]); err != nil {
		h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
		return
	}
	h.admin.Audit(admin.ID, "bot.test", "bot", clean[0], "", middleware.ClientIP(c))
	h.redirect(c, "/admin/bot?success=Pesan+uji+terkirim+ke+"+clean[0])
}

type botCommandRow struct {
	Name        string
	Description string
	AdminOnly   bool
}

// botCommandHelp rows memetakan perintah bot untuk halaman admin.
func botCommandHelp() []botCommandRow {
	return []botCommandRow{
		{Name: "menu", Description: "Daftar semua perintah bot", AdminOnly: false},
		{Name: "produk <kata kunci> [halaman]", Description: "Cari produk MOUNT STORE (publik)", AdminOnly: false},
		{Name: "item <ref>", Description: "Detail produk (slug/kode)", AdminOnly: false},
		{Name: "kategori", Description: "Daftar kategori produk", AdminOnly: false},
		{Name: "beli <ref>", Description: "Tautan checkout web produk", AdminOnly: false},
		{Name: "statistik", Description: "Statistik penjualan toko", AdminOnly: true},
		{Name: "stok [ambang]", Description: "Produk dengan stok menipis", AdminOnly: true},
		{Name: "setstok <ref> <jumlah>", Description: "Ubah stok produk", AdminOnly: true},
		{Name: "setharga <ref> <harga>", Description: "Ubah harga jual produk", AdminOnly: true},
		{Name: "produkon / produkoff <ref>", Description: "Tampilkan / sembunyikan produk", AdminOnly: true},
		{Name: "order [status] [n]", Description: "Order terbaru (pending/lunas/selesai/gagal)", AdminOnly: true},
		{Name: "invoice <nomor>", Description: "Detail satu order", AdminOnly: true},
		{Name: "konfirmasi <nomor>", Description: "Tandai order LUNAS + proses supplier", AdminOnly: true},
		{Name: "cancelorder <nomor>", Description: "Batalkan order belum lunas", AdminOnly: true},
		{Name: "selesaikan <nomor>", Description: "Tandai pesanan joki selesai", AdminOnly: true},
	}
}
