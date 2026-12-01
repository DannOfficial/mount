package handler

import (
        "github.com/gin-gonic/gin"
        "mountstore/internal/bot/botview"
        "mountstore/internal/bot/bridge"
        "mountstore/internal/middleware"
        "strings"
        "time"
)

func (h *Handler) adminBot(c *gin.Context) {
        status := bridge.Status{}
        adminNumbers := ""
        botPhoneNumber := h.settings.String("bot_phone_number", "")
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
        managerStatus := botview.ManagerStatus{}
        var logs []botview.LogEntry
        var botUsers, botGroups []botview.UserRow
        if h.botManager != nil {
                managerStatus = h.botManager.RuntimeStatus()
                logs = h.botManager.RecentLogs(80)
                botUsers = h.botManager.BotUsers(100)
                botGroups = h.botManager.BotGroups(50)
        }
        storeUsers, totalUsers, _ := h.repo.ListUsers(30, 0, "", "", "active")
        activeToday := int64(0)
        dayAgo := time.Now().Add(-24 * time.Hour)
        for _, u := range storeUsers {
                if u.LastLoginAt != nil && u.LastLoginAt.After(dayAgo) {
                        activeToday++
                }
        }
        tgStatus, tgLogs := h.telegramPageData()
        h.render(c, "admin/bot.html", pageData{
                "Title":           "Bot WhatsApp",
                "PageClass":       "admin-page",
                "Status":          status,
                "AdminNumbers":    adminNumbers,
                "BotPhoneNumber":  botPhoneNumber,
                "Notifications":   notifications,
                "Commands":        commandHelp,
                "StartedAtText":   startedAtText,
                "LastCheckedText": lastCheckedText,
                "Manager":         managerStatus,
                "BotLogs":         logs,
                "BotUsers":        botUsers,
                "BotGroups":       botGroups,
                "StoreUsers":      storeUsers,
                "TotalUsers":      totalUsers,
                "ActiveToday":     activeToday,
                "TGStatus":        tgStatus,
                "TGLogs":          tgLogs,
                "Success":         successMessage(c.Query("success")),
                "Error":           c.Query("error"),
        })
}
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
        // Nomor WhatsApp bot untuk pairing (fallback BOT_PHONE_NUMBER dari .env).
        if phoneField := c.PostForm("bot_phone_number"); phoneField != "" || c.Request.Form.Has("bot_phone_number") {
                phone := bridge.NormalizeNumbers([]string{phoneField})
                phoneValue := ""
                if len(phone) > 0 {
                        phoneValue = phone[0]
                }
                if err := h.settings.Set("bot_phone_number", phoneValue); err != nil {
                        h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
                        return
                }
                if h.botManager != nil {
                        h.botManager.SetPhoneNumber(phoneValue)
                }
        }
        h.admin.Audit(admin.ID, "bot.settings", "bot", "bot_admin_numbers", strings.Join(numbers, ","), middleware.ClientIP(c))
        h.redirect(c, "/admin/bot?success=Pengaturan+bot+tersimpan")
}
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
func (h *Handler) adminBotControl(c *gin.Context, action string) {
        admin := middleware.CurrentUser(c)
        if h.botManager == nil {
                h.redirect(c, "/admin/bot?error="+sanitizeURLMessage("manager bot tidak tersedia di mode serverless"))
                return
        }
        var err error
        switch action {
        case "start", "restart":
                // Bot dijalankan walau BOT_ENABLED=false di .env: admin menyalakan dari
                // Control Center secara eksplisit (runtime override, .env tidak diubah).
                h.botManager.SetEnabled(true)
                _ = h.settings.Set("bot_runtime_enabled", "true")
                if action == "start" {
                        err = h.botManager.Start()
                } else {
                        err = h.botManager.Restart()
                }
        case "stop":
                err = h.botManager.Stop()
                _ = h.settings.Set("bot_runtime_enabled", "false")
        default:
                h.redirect(c, "/admin/bot?error=Aksi+tidak+dikenal")
                return
        }
        if err != nil {
                h.redirect(c, "/admin/bot?error="+sanitizeURLMessage(err.Error()))
                return
        }
        h.admin.Audit(admin.ID, "bot."+action, "bot", "", "", middleware.ClientIP(c))
        h.redirect(c, "/admin/bot?success=Bot+berhasil+"+map[string]string{"start": "dijalankan", "stop": "dihentikan", "restart": "direstart"}[action])
}
func (h *Handler) adminBotStart(c *gin.Context)   { h.adminBotControl(c, "start") }
func (h *Handler) adminBotStop(c *gin.Context)    { h.adminBotControl(c, "stop") }
func (h *Handler) adminBotRestart(c *gin.Context) { h.adminBotControl(c, "restart") }

func (h *Handler) adminTelegramStart(c *gin.Context)   { h.adminTelegramControl(c, "start") }
func (h *Handler) adminTelegramStop(c *gin.Context)    { h.adminTelegramControl(c, "stop") }
func (h *Handler) adminTelegramRestart(c *gin.Context) { h.adminTelegramControl(c, "restart") }

type botCommandRow struct {
        Name        string
        Description string
        AdminOnly   bool
}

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
