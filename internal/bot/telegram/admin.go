package telegram

import (
        "context"
        "encoding/json"
        "fmt"
        "strconv"
        "strings"

        "github.com/go-telegram/bot"
        "github.com/go-telegram/bot/models"
)

func jsonUnmarshal(raw string, target interface{}) error {
        return json.Unmarshal([]byte(raw), target)
}

// setupCommands mendaftarkan daftar perintah ke Telegram per scope:
// default, semua chat privat, dan semua grup (event "commands scope").
func (m *Manager) setupCommands(ctx context.Context, app *bot.Bot) {
        public := []models.BotCommand{
                {Command: "start", Description: "Banner & menu utama"},
                {Command: "produk", Description: "Katalog / cari produk"},
                {Command: "kategori", Description: "Daftar kategori produk"},
                {Command: "item", Description: "Detail produk: /item ref"},
                {Command: "beli", Description: "Checkout web: /beli ref"},
                {Command: "cek", Description: "Cek status pesanan"},
                {Command: "kontak", Description: "Kontak & bantuan"},
                {Command: "id", Description: "Lihat Chat ID kamu"},
        }
        admin := append(append([]models.BotCommand{}, public...),
                models.BotCommand{Command: "admin", Description: "Panel admin"},
                models.BotCommand{Command: "statistik", Description: "Statistik toko"},
                models.BotCommand{Command: "stok", Description: "Cek stok menipis"},
                models.BotCommand{Command: "order", Description: "Order terbaru"},
                models.BotCommand{Command: "broadcast", Description: "Broadcast ke semua chat"},
        )
        scopes := []struct {
                scope    models.BotCommandScope
                commands []models.BotCommand
        }{
                {&models.BotCommandScopeDefault{}, public},
                {&models.BotCommandScopeAllPrivateChats{}, admin},
                {&models.BotCommandScopeAllGroupChats{}, public},
        }
        for _, entry := range scopes {
                _, err := app.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: entry.commands, Scope: entry.scope})
                if err != nil {
                        m.record("warn", "SetMyCommands gagal: "+err.Error())
                }
        }
        m.mu.Lock()
        m.commandsRegistered = len(admin)
        m.mu.Unlock()
}

// requireAdmin memastikan perintah hanya dieksekusi owner/admin.
func (m *Manager) requireAdmin(chatID int64) bool {
        if m.IsAdmin(chatID) {
                return true
        }
        m.sendText(chatID, "Perintah ini khusus owner/admin. Tambahkan Chat ID di Control Center - Bot Telegram atau /tgadmin add <id> (owner).")
        return false
}

func adminHelpText() string {
        return "<b>PANDUAN ADMIN TELEGRAM</b>\n\n" +
                "<code>/statistik</code> - ringkasan penjualan\n" +
                "<code>/stok [ambang]</code> - produk stok menipis\n" +
                "<code>/setstok ref jumlah</code> - ubah stok\n" +
                "<code>/setharga ref harga</code> - ubah harga\n" +
                "<code>/produkon ref</code> / <code>/produkoff ref</code>\n" +
                "<code>/order [pending|lunas|selesai|gagal]</code>\n" +
                "<code>/invoice nomor</code> - detail order\n" +
                "<code>/konfirmasi nomor</code> - tandai lunas\n" +
                "<code>/cancelorder nomor</code> - batalkan\n" +
                "<code>/selesaikan nomor</code> - selesaikan joki\n" +
                "<code>/broadcast teks</code> - pesan massal\n" +
                "<code>/tgadmin list|add|del id</code>\n" +
                "<code>/poll pertanyaan|opsi|opsi</code>"
}

func (m *Manager) onAdminPanel(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        if !m.requireAdmin(chatID) {
                return
        }
        _, _ = b.SendMessage(ctx, &bot.SendMessageParams{
                ChatID: chatID,
                Text:   "<b>PANEL ADMIN</b>\n\nPilih aksi cepat di bawah, atau ketik perintah manual.",
                ParseMode: models.ParseModeHTML,
                ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
                        {
                                {Text: "Statistik", CallbackData: "tg:adm:stats"},
                                {Text: "Order Terbaru", CallbackData: "tg:adm:orders"},
                        },
                        {
                                {Text: "Stok Menipis", CallbackData: "tg:adm:lowstock"},
                                {Text: "Panduan", CallbackData: "tg:adm:help"},
                        },
                }},
        })
}

func (m *Manager) sendStats(ctx context.Context, b *bot.Bot, chatID int64) {
        stats, err := m.bridge.StoreStats()
        if err != nil {
                m.sendText(chatID, "Statistik gagal dimuat.")
                return
        }
        keys := []struct {
                key  string
                name string
        }{
                {"products", "Produk aktif"},
                {"orders", "Total order"},
                {"pending", "Order pending"},
                {"paid", "Order lunas"},
                {"completed", "Order selesai"},
                {"failed", "Order gagal"},
                {"revenue", "Pendapatan (Rp)"},
        }
        var sb strings.Builder
        sb.WriteString("<b>STATISTIK TOKO</b>\n")
        for _, item := range keys {
                if value, ok := stats[item.key]; ok {
                        fmt.Fprintf(&sb, "\n%s: <b>%d</b>", item.name, value)
                }
        }
        sb.WriteString("\n\nUpdate: " + nowWIB() + " WIB")
        m.sendText(chatID, sb.String())
}

func (m *Manager) onStatistik(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        m.sendStats(ctx, b, chatID)
}

func (m *Manager) onStok(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        threshold := 10
        args := strings.Fields(strings.TrimPrefix(update.Message.Text, "/stok"))
        if len(args) > 0 {
                if n, err := strconv.Atoi(args[0]); err == nil && n >= 0 {
                        threshold = n
                }
        }
        m.sendStok(ctx, b, chatID, threshold)
}

func (m *Manager) sendStok(ctx context.Context, b *bot.Bot, chatID int64, threshold int) {
        items, err := m.bridge.LowStock(threshold)
        if err != nil {
                m.sendText(chatID, "Gagal memuat stok.")
                return
        }
        if len(items) == 0 {
                m.sendText(chatID, fmt.Sprintf("Tidak ada produk dengan stok <= %d.", threshold))
                return
        }
        var sb strings.Builder
        fmt.Fprintf(&sb, "<b>STOK MENIPIS (<= %d)</b>\n\n", threshold)
        for i, p := range items {
                stock := "habis"
                if !p.Unlimited {
                        stock = strconv.Itoa(p.Stock)
                }
                if p.Unlimited {
                        stock = "unlimited"
                }
                fmt.Fprintf(&sb, "%d. <b>%s</b> - stok %s - ubah: /setstok %s jumlah\n", i+1, escapeHTML(p.Name), stock, escapeHTML(p.Slug))
        }
        m.sendText(chatID, sb.String())
}

func (m *Manager) onSetStok(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        args := strings.Fields(strings.TrimPrefix(update.Message.Text, "/setstok"))
        if len(args) < 2 {
                m.sendText(chatID, "Format: <code>/setstok ref jumlah</code>")
                return
        }
        amount, err := strconv.Atoi(args[len(args)-1])
        if err != nil {
                m.sendText(chatID, "Jumlah harus angka.")
                return
        }
        ref := strings.Join(args[:len(args)-1], " ")
        p, err := m.bridge.UpdateStock(ref, amount)
        if err != nil {
                m.sendText(chatID, "Gagal: "+escapeHTML(err.Error()))
                return
        }
        m.sendText(chatID, fmt.Sprintf("Stok <b>%s</b> sekarang %d.", escapeHTML(p.Name), p.Stock))
}

func (m *Manager) onSetHarga(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        args := strings.Fields(strings.TrimPrefix(update.Message.Text, "/setharga"))
        if len(args) < 2 {
                m.sendText(chatID, "Format: <code>/setharga ref harga</code>")
                return
        }
        price, err := strconv.ParseInt(args[len(args)-1], 10, 64)
        if err != nil || price <= 0 {
                m.sendText(chatID, "Harga harus angka > 0.")
                return
        }
        ref := strings.Join(args[:len(args)-1], " ")
        p, err := m.bridge.UpdatePrice(ref, price)
        if err != nil {
                m.sendText(chatID, "Gagal: "+escapeHTML(err.Error()))
                return
        }
        m.sendText(chatID, fmt.Sprintf("Harga <b>%s</b> sekarang Rp %s.", escapeHTML(p.Name), formatMoney(p.Price)))
}

func (m *Manager) onProdukToggle(visible bool) bot.HandlerFunc {
        return func(ctx context.Context, b *bot.Bot, update *models.Update) {
                chatID := m.chatID(update)
                if chatID == 0 || !m.requireAdmin(chatID) {
                        return
                }
                ref := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/produkon"))
                if !visible {
                        ref = strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/produkoff"))
                }
                if ref == "" {
                        m.sendText(chatID, "Format: /produkon ref")
                        return
                }
                p, err := m.bridge.ToggleProduct(ref)
                if err != nil {
                        m.sendText(chatID, "Gagal: "+escapeHTML(err.Error()))
                        return
                }
                state := "disembunyikan"
                if visible {
                        state = "ditampilkan"
                }
                m.sendText(chatID, fmt.Sprintf("Produk <b>%s</b> %s.", escapeHTML(p.Name), state))
        }
}

func (m *Manager) onOrderList(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        args := strings.Fields(strings.TrimPrefix(update.Message.Text, "/order"))
        status := ""
        if len(args) > 0 {
                status = args[0]
        }
        m.sendOrders(ctx, b, chatID, status, 0)
}

func (m *Manager) sendOrders(ctx context.Context, b *bot.Bot, chatID int64, status string, _ int) {
        orders, err := m.bridge.RecentOrders(status, 10)
        if err != nil {
                m.sendText(chatID, "Gagal memuat order.")
                return
        }
        if len(orders) == 0 {
                m.sendText(chatID, "Tidak ada order"+orderStatusSuffix(status)+".")
                return
        }
        var sb strings.Builder
        sb.WriteString("<b>ORDER TERBARU</b>\n\n")
        for _, o := range orders {
                fmt.Fprintf(&sb, "- <b>%s</b> %s\n    Rp %s - %s/%s\n\n",
                        escapeHTML(o.Number), escapeHTML(truncateString(o.Product, 40)), formatMoney(o.Total),
                        escapeHTML(strings.ToUpper(o.Status)), escapeHTML(strings.ToUpper(o.PaymentStatus)))
        }
        sb.WriteString("Detail: /invoice nomor")
        m.sendText(chatID, sb.String())
}

func orderStatusSuffix(status string) string {
        if status != "" {
                return " berstatus " + escapeHTML(status)
        }
        return ""
}

func (m *Manager) onInvoice(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        ref := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/invoice"))
        m.sendInvoice(ctx, b, chatID, ref)
}

func (m *Manager) sendInvoice(ctx context.Context, b *bot.Bot, chatID int64, ref string) {
        if ref == "" {
                m.sendText(chatID, "Format: <code>/invoice MST-12345</code>")
                return
        }
        order, err := m.bridge.OrderDetail(ref)
        if err != nil || order == nil {
                m.sendText(chatID, "Order \""+escapeHTML(ref)+"\" tidak ditemukan.")
                return
        }
        var sb strings.Builder
        fmt.Fprintf(&sb, "<b>ORDER %s</b>\n", escapeHTML(order.Number))
        fmt.Fprintf(&sb, "Produk: %s\n", escapeHTML(order.Product))
        fmt.Fprintf(&sb, "Total: Rp %s\n", formatMoney(order.Total))
        fmt.Fprintf(&sb, "Status: %s\n", escapeHTML(strings.ToUpper(order.Status)))
        fmt.Fprintf(&sb, "Pembayaran: %s\n", escapeHTML(strings.ToUpper(order.PaymentStatus)))
        if order.Destination != "" {
                fmt.Fprintf(&sb, "Tujuan: %s\n", escapeHTML(order.Destination))
        }
        if detail := jokiDetails(order.CustomerData); detail != "" {
                sb.WriteString(detail)
        }
        if order.FailureReason != "" {
                fmt.Fprintf(&sb, "Catatan: %s\n", escapeHTML(order.FailureReason))
        }
        rows := [][]models.InlineKeyboardButton{}
        if order.PaymentStatus == "pending" {
                rows = append(rows, []models.InlineKeyboardButton{
                        {Text: "Tandai Lunas", CallbackData: "tg:do:konfirmasi:" + escapeHTML(order.Number)},
                        {Text: "Batalkan", CallbackData: "tg:do:cancelorder:" + escapeHTML(order.Number)},
                })
        }
        if strings.Contains(strings.ToLower(order.Product), "joki") && order.Status != "completed" {
                rows = append(rows, []models.InlineKeyboardButton{
                        {Text: "Selesaikan Joki", CallbackData: "tg:do:selesaikan:" + escapeHTML(order.Number)},
                })
        }
        msg := bot.SendMessageParams{ChatID: chatID, Text: sb.String(), ParseMode: models.ParseModeHTML}
        if len(rows) > 0 {
                msg.ReplyMarkup = models.InlineKeyboardMarkup{InlineKeyboard: rows}
        }
        _, _ = b.SendMessage(ctx, &msg)
}

func (m *Manager) runOrderAction(ctx context.Context, b *bot.Bot, chatID int64, action, ref string) {
        if !m.requireAdmin(chatID) {
                return
        }
        var reply string
        var err error
        switch action {
        case "konfirmasi":
                reply, err = m.bridge.ConfirmOrder(ref)
        case "cancelorder":
                reply, err = m.bridge.CancelOrder(ref)
        case "selesaikan":
                reply, err = m.bridge.CompleteOrder(ref)
        default:
                m.sendText(chatID, "Aksi tidak dikenal.")
                return
        }
        if err != nil {
                m.sendText(chatID, "Gagal: "+escapeHTML(err.Error()))
                return
        }
        m.sendText(chatID, reply)
}

func (m *Manager) onKonfirmasi(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.runOrderAction(ctx, b, chatID, "konfirmasi", strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/konfirmasi")))
}

func (m *Manager) onCancelOrder(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.runOrderAction(ctx, b, chatID, "cancelorder", strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/cancelorder")))
}

func (m *Manager) onSelesaikan(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.runOrderAction(ctx, b, chatID, "selesaikan", strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/selesaikan")))
}

// onBroadcast mengirim pesan ke semua chat yang pernah berinteraksi.
func (m *Manager) onBroadcast(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 || !m.requireAdmin(chatID) {
                return
        }
        text := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/broadcast"))
        if text == "" {
                m.sendText(chatID, "Format: <code>/broadcast teks pesan</code>")
                return
        }
        targets := m.KnownChats()
        sent := 0
        for _, target := range targets {
                m.sendText(target, "<b>PENGUMUMAN</b>\n\n"+escapeHTML(text))
                sent++
        }
        m.sendText(chatID, fmt.Sprintf("Broadcast terkirim ke %d chat.", sent))
}

// onTGAdmin mengelola admin Telegram (owner-only).
func (m *Manager) onTGAdmin(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        if m.OwnerID() > 0 && chatID != m.OwnerID() {
                m.sendText(chatID, "Perintah /tgadmin hanya untuk owner.")
                return
        }
        args := strings.Fields(strings.TrimPrefix(update.Message.Text, "/tgadmin"))
        if len(args) == 0 || args[0] == "list" {
                m.sendText(chatID, fmt.Sprintf("Owner: <code>%d</code>\nAdmin: %s", m.OwnerID(), adminListText(m.AdminIDs())))
                return
        }
        switch args[0] {
        case "add":
                if len(args) < 2 {
                        m.sendText(chatID, "Format: /tgadmin add <chat_id>")
                        return
                }
                id := parseID(args[1])
                if id <= 0 {
                        m.sendText(chatID, "Chat ID tidak valid.")
                        return
                }
                ids := m.AdminIDs()
                ids = append(ids, id)
                m.SetAdminIDs(ids)
                m.sendText(chatID, "Admin ditambahkan: "+strconv.FormatInt(id, 10))
        case "del":
                if len(args) < 2 {
                        m.sendText(chatID, "Format: /tgadmin del <chat_id>")
                        return
                }
                id := parseID(args[1])
                var ids []int64
                for _, item := range m.AdminIDs() {
                        if item != id {
                                ids = append(ids, item)
                        }
                }
                m.SetAdminIDs(ids)
                m.sendText(chatID, "Admin dihapus: "+strconv.FormatInt(id, 10))
        case "owner":
                if len(args) < 2 {
                        m.sendText(chatID, "Format: /tgadmin owner <chat_id>")
                        return
                }
                id := parseID(args[1])
                if id <= 0 {
                        m.sendText(chatID, "Chat ID tidak valid.")
                        return
                }
                m.SetOwnerID(id)
                m.sendText(chatID, "Owner baru: "+strconv.FormatInt(id, 10))
        default:
                m.sendText(chatID, "Sub-perintah: list, add, del, owner")
        }
}

func adminListText(ids []int64) string {
        if len(ids) == 0 {
                return "(kosong)"
        }
        parts := make([]string, 0, len(ids))
        for _, id := range ids {
                parts = append(parts, strconv.FormatInt(id, 10))
        }
        return strings.Join(parts, ", ")
}

// onPoll membuat poll di chat (fitur event poll).
func (m *Manager) onPoll(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        raw := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/poll"))
        parts := strings.Split(raw, "|")
        if len(parts) < 3 {
                m.sendText(chatID, "Format: <code>/poll pertanyaan|opsi1|opsi2|opsi3</code>")
                return
        }
        question := strings.TrimSpace(parts[0])
        options := make([]models.InputPollOption, 0, len(parts)-1)
        for _, part := range parts[1:] {
                if text := strings.TrimSpace(part); text != "" {
                        options = append(options, models.InputPollOption{Text: text})
                }
        }
        if len(options) < 2 {
                m.sendText(chatID, "Minimal 2 opsi.")
                return
        }
        _, err := b.SendPoll(ctx, &bot.SendPollParams{
                ChatID:      chatID,
                Question:    question,
                Options:     options,
                IsAnonymous: boolPtr(false),
        })
        if err != nil {
                m.sendText(chatID, "Gagal membuat poll: "+escapeHTML(err.Error()))
        }
}

func boolPtr(value bool) *bool { return &value }

// onInlineQuery menyediakan hasil pencarian produk saat pengguna mengetik
// nama bot di kotak chat mana pun (share produk).
func (m *Manager) onInlineQuery(ctx context.Context, b *bot.Bot, update *models.Update) {
        if update.InlineQuery == nil || m.bridge == nil {
                return
        }
        query := strings.TrimSpace(update.InlineQuery.Query)
        products, _, err := m.bridge.SearchProducts(query, 1, 8, false)
        if err != nil || len(products) == 0 {
                _, _ = b.AnswerInlineQuery(ctx, &bot.AnswerInlineQueryParams{
                        InlineQueryID: update.InlineQuery.ID,
                        Results:       []models.InlineQueryResult{},
                        CacheTime:     30,
                })
                return
        }
        m.mu.Lock()
        appURL := m.opts.AppURL
        m.mu.Unlock()
        results := make([]models.InlineQueryResult, 0, len(products))
        for i, p := range products {
                results = append(results, &models.InlineQueryResultArticle{
                        ID:          strconv.Itoa(i),
                        Title:       p.Name,
                        Description: fmt.Sprintf("Rp %s - stok %d", formatMoney(p.Price), p.Stock),
                        InputMessageContent: models.InputTextMessageContent{
                                MessageText: fmt.Sprintf("Mau beli <b>%s</b> seharga <b>Rp %s</b> di MOUNT STORE", escapeHTML(p.Name), formatMoney(p.Price)),
                                ParseMode:   models.ParseModeHTML,
                        },
                        ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
                                {{Text: "Beli via Web", URL: appURL + "/checkout/" + p.Slug}},
                        }},
                })
        }
        _, _ = b.AnswerInlineQuery(ctx, &bot.AnswerInlineQueryParams{
                InlineQueryID: update.InlineQuery.ID,
                Results:       results,
                CacheTime:     20,
        })
}

// onKategori menampilkan daftar kategori (perintah /kategori).
func (m *Manager) onKategori(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.sendKategori(ctx, b, chatID)
}

// onProduk mencari/menampilkan katalog: /produk [kata kunci].
func (m *Manager) onProduk(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        query := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/produk"))
        query = strings.TrimSpace(strings.TrimPrefix(query, "/katalog"))
        page := 0
        if strings.HasSuffix(query, " 2") || strings.HasSuffix(query, " hal 2") {
                page = 1
                query = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(query, " hal 2"), " 2"))
        }
        m.sendCatalog(ctx, b, chatID, query, page)
}

// onItem detail produk: /item <ref>.
func (m *Manager) onItem(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        ref := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/item"))
        if ref == "" {
                m.sendText(chatID, "Format: <code>/item mobile-legends-86-diamond</code>")
                return
        }
        m.sendItemDetail(ctx, b, chatID, ref)
}

// onBeli tautan checkout: /beli <ref>.
func (m *Manager) onBeli(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        ref := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/beli"))
        if ref == "" {
                m.sendText(chatID, "Format: <code>/beli mobile-legends-86-diamond</code>")
                return
        }
        m.sendBeli(ctx, b, chatID, ref)
}

// onCek status pesanan: /cek <nomor> (publik: pembeli bisa cek sendiri).
func (m *Manager) onCek(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        ref := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/cek"))
        if ref == "" {
                m.sendText(chatID, "Format: <code>/cek MST-12345</code>")
                return
        }
        m.sendInvoice(ctx, b, chatID, ref)
}

// eventTitle judul + ikon pesan notifikasi per event (paralel dengan bridge WA).
func eventTitle(event string) (title, icon string) {
        switch event {
        case "order_created":
                return "PESANAN BARU", "\U0001F6D2"
        case "payment_success":
                return "PEMBAYARAN BERHASIL", "\u2705"
        case "order_processing":
                return "PESANAN DIPROSES", "\u23F3"
        case "order_success":
                return "PESANAN SELESAI", "\U0001F389"
        case "order_failed":
                return "PESANAN GAGAL", "\u274C"
        case "order_expired":
                return "PESANAN KEDALUWARSA", "\u231B"
        case "order_cancelled":
                return "PESANAN DIBATALKAN", "\U0001F6AB"
        case "topup_success":
                return "TOP UP SALDO BERHASIL", "\U0001F4B0"
        case "payout_created":
                return "PENCAIRAN DIBUAT", "\U0001F4B8"
        case "payout_success":
                return "PENCAIRAN BERHASIL", "\u2705"
        }
        return "", ""
}
