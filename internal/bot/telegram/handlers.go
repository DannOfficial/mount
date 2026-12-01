package telegram

import (
        "context"
        "fmt"
        "strconv"
        "strings"
        "time"

        "github.com/go-telegram/bot"
        "github.com/go-telegram/bot/models"
)

const perPage = 6

// registerHandlers memasang seluruh event handler bot: perintah teks,
// callback query (tombol), dan middleware untuk event lainnya (poll answer,
// my_chat_member, chat_member, edited message, channel post, dll).
func registerHandlers(app *bot.Bot, m *Manager) {
        // ---- Perintah publik ----
        app.RegisterHandler(bot.HandlerTypeMessageText, "/start", bot.MatchTypeExact, m.onStart)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/menu", bot.MatchTypeExact, m.onMenu)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/help", bot.MatchTypeExact, m.onHelp)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/bantuan", bot.MatchTypeExact, m.onHelp)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/kategori", bot.MatchTypeExact, m.onKategori)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/kontak", bot.MatchTypeExact, m.onKontak)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/id", bot.MatchTypeExact, m.onID)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/produk", bot.MatchTypePrefix, m.onProduk)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/katalog", bot.MatchTypePrefix, m.onProduk)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/item", bot.MatchTypePrefix, m.onItem)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/beli", bot.MatchTypePrefix, m.onBeli)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/cek", bot.MatchTypePrefix, m.onCek)

        // ---- Perintah admin/owner ----
        app.RegisterHandler(bot.HandlerTypeMessageText, "/admin", bot.MatchTypeExact, m.onAdminPanel)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/statistik", bot.MatchTypeExact, m.onStatistik)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/stok", bot.MatchTypePrefix, m.onStok)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/setstok", bot.MatchTypePrefix, m.onSetStok)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/setharga", bot.MatchTypePrefix, m.onSetHarga)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/produkon", bot.MatchTypePrefix, m.onProdukToggle(true))
        app.RegisterHandler(bot.HandlerTypeMessageText, "/produkoff", bot.MatchTypePrefix, m.onProdukToggle(false))
        app.RegisterHandler(bot.HandlerTypeMessageText, "/order", bot.MatchTypePrefix, m.onOrderList)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/invoice", bot.MatchTypePrefix, m.onInvoice)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/konfirmasi", bot.MatchTypePrefix, m.onKonfirmasi)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/cancelorder", bot.MatchTypePrefix, m.onCancelOrder)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/selesaikan", bot.MatchTypePrefix, m.onSelesaikan)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/broadcast", bot.MatchTypePrefix, m.onBroadcast)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/tgadmin", bot.MatchTypePrefix, m.onTGAdmin)
        app.RegisterHandler(bot.HandlerTypeMessageText, "/poll", bot.MatchTypePrefix, m.onPoll)

        // ---- Callback query: semua tombol inline diawali "tg:" ----
        app.RegisterHandler(bot.HandlerTypeCallbackQueryData, "tg:", bot.MatchTypePrefix, m.onCallback)

        // ---- Inline query: bagikan produk dari kotak chat mana pun ----
        app.RegisterHandler(bot.HandlerTypeInlineQuery, "", bot.MatchTypePrefix, m.onInlineQuery)

        // ---- Event lainnya via middleware (poll, grup, member, edited, dll) ----
        app.RegisterHandler(bot.HandlerTypeMessageText, "", bot.MatchTypePrefix, m.onAnyText)
}

func (m *Manager) chatID(update *models.Update) int64 {
        switch {
        case update.Message != nil:
                return update.Message.Chat.ID
        case update.CallbackQuery != nil && update.CallbackQuery.Message.Message != nil:
                return update.CallbackQuery.Message.Message.Chat.ID
        case update.EditedMessage != nil:
                return update.EditedMessage.Chat.ID
        case update.ChannelPost != nil:
                return update.ChannelPost.Chat.ID
        }
        return 0
}

func (m *Manager) messageID(update *models.Update) int {
        if update.CallbackQuery != nil && update.CallbackQuery.Message.Message != nil {
                return update.CallbackQuery.Message.Message.ID
        }
        return 0
}

func (m *Manager) fromName(update *models.Update) string {
        if update.Message != nil && update.Message.From != nil {
                return update.Message.From.FirstName
        }
        if update.CallbackQuery != nil {
                return update.CallbackQuery.From.FirstName
        }
        return ""
}

func (m *Manager) isGroup(chat *models.Chat) bool {
        return chat != nil && (chat.Type == models.ChatTypeGroup || chat.Type == models.ChatTypeSupergroup)
}

// answer mengonfirmasi callback query agar jam pasien berhenti berputar.
func (m *Manager) answer(ctx context.Context, b *bot.Bot, update *models.Update, text string) {
        if update.CallbackQuery == nil {
                return
        }
        _, _ = b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
                CallbackQueryID: update.CallbackQuery.ID,
                Text:            text,
                ShowAlert:       false,
        })
}

// onStart mengirim banner slide utama (carousel) + foto banner toko.
func (m *Manager) onStart(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.recordKnownChat(chatID)
        name := m.fromName(update)
        m.sendBanner(ctx, b, chatID, name)
}

// sendBanner mengirim foto hero + carousel slide teks dengan tombol navigasi.
func (m *Manager) sendBanner(ctx context.Context, b *bot.Bot, chatID int64, name string) {
        m.mu.Lock()
        appURL := m.opts.AppURL
        name2 := m.opts.Name
        m.mu.Unlock()
        // Foto banner utama toko (dari halaman depan web).
        photoURL := appURL + "/static/images/banners/banner-mlbb.jpg"
        _, _ = b.SendPhoto(ctx, &bot.SendPhotoParams{
                ChatID:   chatID,
                Photo:    &models.InputFileString{Data: photoURL},
                Caption:  fmt.Sprintf("<b>%s</b>\nTop up game, pulsa, dan joki — proses otomatis 24 jam.", escapeHTML(name2)),
                ParseMode: models.ParseModeHTML,
        })
        slides := m.buildSlides()
        m.sendSlide(ctx, b, chatID, slides, 0, name)
}

// sendSlide mengirim satu slide carousel dengan tombol ◀ ▶ + menu utama.
func (m *Manager) sendSlide(ctx context.Context, b *bot.Bot, chatID int64, slides []string, index int, name string) {
        if len(slides) == 0 {
                return
        }
        if index < 0 {
                index = len(slides) - 1
        }
        if index >= len(slides) {
                index = 0
        }
        dots := make([]string, len(slides))
        for i := range dots {
                if i == index {
                        dots[i] = "\u25C9"
                } else {
                        dots[i] = "\u25CB"
                }
        }
        text := slides[index] + "\n\n" + strings.Join(dots, "  ") + fmt.Sprintf("  (%d/%d)", index+1, len(slides))
        _, _ = b.SendMessage(ctx, &bot.SendMessageParams{
                ChatID: chatID,
                Text:   text,
                ParseMode: models.ParseModeHTML,
                LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: boolPtr(true)},
                ReplyMarkup:        m.bannerKeyboard(index, len(slides)),
        })
}

func (m *Manager) bannerKeyboard(index, total int) models.InlineKeyboardMarkup {
        nav := models.InlineKeyboardButton{Text: "\u25C0 Sebelumnya", CallbackData: fmt.Sprintf("tg:banner:%d", index-1)}
        if total <= 1 {
                nav.CallbackData = "tg:noop"
        }
        row1 := []models.InlineKeyboardButton{
                nav,
                {Text: "Berikutnya \u25B6", CallbackData: fmt.Sprintf("tg:banner:%d", index+1)},
        }
        row2 := []models.InlineKeyboardButton{
                {Text: "Katalog Produk", CallbackData: "tg:katalog:0"},
                {Text: "Cek Pesanan", CallbackData: "tg:menu:cek"},
        }
        row3 := []models.InlineKeyboardButton{
                {Text: "Kategori", CallbackData: "tg:kategori"},
                {Text: "Bantuan", CallbackData: "tg:menu:help"},
        }
        return models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{row1, row2, row3}}
}

// buildSlides menyusun slide banner dinamis dari data toko realtime.
func (m *Manager) buildSlides() []string {
        m.mu.Lock()
        name := m.opts.Name
        m.mu.Unlock()
        slides := []string{}
        stats := map[string]int64{}
        if m.bridge != nil {
                if s, err := m.bridge.StoreStats(); err == nil {
                        stats = s
                }
        }
        products := "Banyak"
        if v, ok := stats["products"]; ok && v > 0 {
                products = strconv.FormatInt(v, 10)
        }
        orders := int64(0)
        if v, ok := stats["orders"]; ok {
                orders = v
        }
        slide1 := fmt.Sprintf(
                "<b>%s</b>\n<i>Toko top up &amp; layanan game otomatis</i>\n\n"+
                        "Produk aktif: <b>%s</b>\nOrder terproses: <b>%d</b>\nJam operasional: <b>24/7</b>\n\n"+
                        "Gunakan tombol di bawah untuk melihat katalog atau ketik:\n"+
                        "<code>/produk &lt;kata kunci&gt;</code> - cari produk\n"+
                        "<code>/kategori</code> - daftar kategori",
                escapeHTML(name), escapeHTML(products), orders)
        slides = append(slides, slide1)
        if m.bridge != nil {
                popular, _, err := m.bridge.SearchProducts("", 1, 5, false)
                if err == nil && len(popular) > 0 {
                        var sb strings.Builder
                        sb.WriteString("<b>PRODUK POPULER</b>\n")
                        for i, p := range popular {
                                fmt.Fprintf(&sb, "\n%d. <b>%s</b>\n    Rp %s - /beli %s", i+1, escapeHTML(p.Name), formatMoney(p.Price), escapeHTML(p.Slug))
                        }
                        sb.WriteString("\n\nGeser untuk slide berikutnya.")
                        slides = append(slides, sb.String())
                }
        }
        slide3 := "<b>CARA ORDER</b>\n\n" +
                "1. Cari produk: <code>/produk mobile legends</code>\n" +
                "2. Lihat detail: <code>/item &lt;ref&gt;</code>\n" +
                "3. Checkout via web: <code>/beli &lt;ref&gt;</code>\n" +
                "4. Bayar dengan QRIS &amp; saldo - terverifikasi otomatis\n" +
                "5. Cek status: <code>/cek &lt;nomor order&gt;</code>\n\n" +
                "Produk dikirim otomatis setelah pembayaran terverifikasi."
        slides = append(slides, slide3)
        slide4 := "<b>BANTUAN &amp; KONTAK</b>\n\n" +
                "Semua transaksi tercatat dan terverifikasi otomatis.\n" +
                "Kendala order? Siapkan nomor invoice lalu hubungi admin.\n\n" +
                "Perintah cepat:\n<code>/cek &lt;nomor&gt;</code> - status pesanan\n<code>/kategori</code> - jelajah katalog\n" +
                "<code>/menu</code> - daftar perintah lengkap"
        slides = append(slides, slide4)
        return slides
}

// onCallback router tombol inline.
func (m *Manager) onCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
        if update.CallbackQuery == nil {
                return
        }
        data := strings.TrimPrefix(update.CallbackQuery.Data, "tg:")
        chatID := m.chatID(update)
        if chatID == 0 {
                m.answer(ctx, b, update, "")
                return
        }
        m.recordKnownChat(chatID)
        parts := strings.Split(data, ":")
        switch parts[0] {
        case "noop":
                m.answer(ctx, b, update, "")
        case "banner":
                idx, _ := strconv.Atoi(strings.Join(parts[1:], ":"))
                if idx < 0 {
                        idx = 0
                }
                m.answer(ctx, b, update, "")
                m.editSlide(ctx, b, chatID, m.messageID(update), idx)
        case "katalog":
                page := 0
                if len(parts) > 1 {
                        page, _ = strconv.Atoi(parts[1])
                }
                m.answer(ctx, b, update, "Memuat katalog...")
                m.sendCatalog(ctx, b, chatID, "", page)
        case "kat":
                if len(parts) < 2 {
                        m.answer(ctx, b, update, "")
                        return
                }
                m.answer(ctx, b, update, "")
                m.sendKategori(ctx, b, chatID)
        case "prodpage":
                // prodpage:<query>:<page>
                query := ""
                page := 0
                if len(parts) >= 2 {
                        query = parts[1]
                }
                if len(parts) >= 3 {
                        page, _ = strconv.Atoi(parts[2])
                }
                m.answer(ctx, b, update, "")
                m.sendCatalog(ctx, b, chatID, query, page)
        case "item":
                if len(parts) < 2 {
                        m.answer(ctx, b, update, "")
                        return
                }
                m.answer(ctx, b, update, "")
                m.sendItemDetail(ctx, b, chatID, strings.Join(parts[1:], ":"))
        case "buy":
                if len(parts) < 2 {
                        m.answer(ctx, b, update, "")
                        return
                }
                m.answer(ctx, b, update, "Membuka checkout web")
                m.sendBeli(ctx, b, chatID, strings.Join(parts[1:], ":"))
        case "menu":
                sub := ""
                if len(parts) > 1 {
                        sub = parts[1]
                }
                m.answer(ctx, b, update, "")
                switch sub {
                case "help":
                        m.onHelp(ctx, b, update)
                case "cek":
                        m.sendText(chatID, "Kirim: <code>/cek &lt;nomor order&gt;</code>\nContoh: <code>/cek MST-12345</code>")
                case "admin":
                        m.onAdminPanel(ctx, b, update)
                default:
                        m.sendBanner(ctx, b, chatID, m.fromName(update))
                }
        case "do":
                // do:<aksi>:<ref> - tombol aksi order di kartu invoice
                if len(parts) < 3 {
                        m.answer(ctx, b, update, "")
                        return
                }
                m.answer(ctx, b, update, "Memproses...")
                m.runOrderAction(ctx, b, chatID, parts[1], strings.Join(parts[2:], ":"))
        case "adm":
                m.answer(ctx, b, update, "")
                if !m.IsAdmin(chatID) {
                        m.sendText(chatID, "Panel khusus owner/admin.")
                        return
                }
                switch parts[1] {
                case "stats":
                        m.sendStats(ctx, b, chatID)
                case "orders":
                        m.sendOrders(ctx, b, chatID, "", 0)
                case "lowstock":
                        m.sendStok(ctx, b, chatID, 10)
                case "help":
                        m.sendText(chatID, adminHelpText())
                default:
                        m.sendText(chatID, "Menu tidak dikenal.")
                }
        default:
                m.answer(ctx, b, update, "")
        }
}

// editSlide mengganti isi slide di pesan yang sama (efek carousel).
func (m *Manager) editSlide(ctx context.Context, b *bot.Bot, chatID int64, messageID int, index int) {
        if messageID == 0 {
                m.sendSlide(ctx, b, chatID, m.buildSlides(), index, "")
                return
        }
        slides := m.buildSlides()
        if len(slides) == 0 {
                return
        }
        index = ((index % len(slides)) + len(slides)) % len(slides)
        dots := make([]string, len(slides))
        for i := range dots {
                if i == index {
                        dots[i] = "\u25C9"
                } else {
                        dots[i] = "\u25CB"
                }
        }
        text := slides[index] + "\n\n" + strings.Join(dots, "  ") + fmt.Sprintf("  (%d/%d)", index+1, len(slides))
        _, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
                ChatID:      chatID,
                MessageID:   messageID,
                Text:        text,
                ParseMode:   models.ParseModeHTML,
                ReplyMarkup: m.bannerKeyboard(index, len(slides)),
        })
        if err != nil {
                // fallback: kirim slide baru bila pesan lama tidak bisa diedit
                m.sendSlide(ctx, b, chatID, slides, index, "")
        }
}

// sendCatalog mengirim daftar produk + tombol navigasi halaman.
func (m *Manager) sendCatalog(ctx context.Context, b *bot.Bot, chatID int64, query string, page int) {
        if m.bridge == nil {
                m.sendText(chatID, "Database toko belum siap.")
                return
        }
        products, total, err := m.bridge.SearchProducts(query, page+1, perPage, m.IsAdmin(chatID))
        if err != nil {
                m.sendText(chatID, "Gagal memuat produk: "+escapeHTML(err.Error()))
                return
        }
        if len(products) == 0 {
                m.sendText(chatID, "Tidak ada produk"+querySuffix(query)+". Coba kata kunci lain: <code>/produk mobile legends</code>")
                return
        }
        pages := (total + perPage - 1) / perPage
        var sb strings.Builder
        if query != "" {
                fmt.Fprintf(&sb, "<b>HASIL: %s</b> (%d produk)\n\n", escapeHTML(query), total)
        } else {
                fmt.Fprintf(&sb, "<b>KATALOG PRODUK</b> (%d produk)\n\n", total)
        }
        for i, p := range products {
                stock := "tersedia"
                if !p.Unlimited && p.Stock <= 0 {
                        stock = "habis"
                }
                fmt.Fprintf(&sb, "%d. <b>%s</b>\n    Rp %s - %s\n    Detail: /item %s\n\n",
                        page*perPage+i+1, escapeHTML(p.Name), formatMoney(p.Price), stock, escapeHTML(p.Slug))
        }
        rows := make([][]models.InlineKeyboardButton, 0, 3)
        navRow := []models.InlineKeyboardButton{}
        if page > 0 {
                navRow = append(navRow, models.InlineKeyboardButton{Text: "\u25C0", CallbackData: "tg:prodpage:" + query + ":" + strconv.Itoa(page-1)})
        }
        navRow = append(navRow, models.InlineKeyboardButton{Text: fmt.Sprintf("%d/%d", page+1, pages), CallbackData: "tg:noop"})
        if page+1 < pages {
                navRow = append(navRow, models.InlineKeyboardButton{Text: "\u25B6", CallbackData: "tg:prodpage:" + query + ":" + strconv.Itoa(page+1)})
        }
        rows = append(rows, navRow, []models.InlineKeyboardButton{
                {Text: "Menu Utama", CallbackData: "tg:menu:home"},
        })
        _, _ = b.SendMessage(ctx, &bot.SendMessageParams{
                ChatID:     chatID,
                Text:       sb.String(),
                ParseMode:  models.ParseModeHTML,
                ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: rows},
        })
}

func querySuffix(query string) string {
        if query != "" {
                return " untuk \"" + escapeHTML(query) + "\""
        }
        return ""
}

// sendKategori mengirim daftar kategori dengan jumlah produk.
func (m *Manager) sendKategori(ctx context.Context, b *bot.Bot, chatID int64) {
        if m.bridge == nil {
                m.sendText(chatID, "Database toko belum siap.")
                return
        }
        cats, err := m.bridge.Categories()
        if err != nil || len(cats) == 0 {
                m.sendText(chatID, "Kategori belum tersedia.")
                return
        }
        var sb strings.Builder
        sb.WriteString("<b>KATEGORI PRODUK</b>\n\n")
        rows := make([][]models.InlineKeyboardButton, 0, len(cats)+1)
        for _, c := range cats {
                fmt.Fprintf(&sb, "- %s (%d produk)\n", escapeHTML(c.Name), c.Count)
                rows = append(rows, []models.InlineKeyboardButton{
                        {Text: fmt.Sprintf("%s (%d)", c.Name, c.Count), CallbackData: "tg:prodpage:" + escapeHTML(c.Slug) + ":0"},
                })
        }
        rows = append(rows, []models.InlineKeyboardButton{{Text: "Menu Utama", CallbackData: "tg:menu:home"}})
        _, _ = b.SendMessage(ctx, &bot.SendMessageParams{
                ChatID:     chatID,
                Text:       sb.String(),
                ParseMode:  models.ParseModeHTML,
                ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: rows},
        })
}

func (m *Manager) sendItemDetail(ctx context.Context, b *bot.Bot, chatID int64, ref string) {
        if m.bridge == nil {
                m.sendText(chatID, "Database toko belum siap.")
                return
        }
        p, err := m.bridge.ProductDetail(ref)
        if err != nil || p == nil {
                m.sendText(chatID, "Produk \""+escapeHTML(ref)+"\" tidak ditemukan. Gunakan /produk untuk mencari.")
                return
        }
        stock := "unlimited"
        if !p.Unlimited {
                stock = strconv.Itoa(p.Stock) + " tersisa"
        }
        text := fmt.Sprintf("<b>%s</b>\n\nBrand: %s\nKategori: %s\nHarga: <b>Rp %s</b>\nStok: %s\nTerjual: %d\n\nBeli: /beli %s",
                escapeHTML(p.Name), escapeHTML(p.Brand), escapeHTML(p.Category), formatMoney(p.Price), stock, p.Sold, escapeHTML(p.Slug))
        _, _ = b.SendMessage(ctx, &bot.SendMessageParams{
                ChatID:    chatID,
                Text:      text,
                ParseMode: models.ParseModeHTML,
                ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
                        {{Text: "Beli Sekarang", CallbackData: "tg:buy:" + escapeHTML(p.Slug)}},
                        {{Text: "Katalog", CallbackData: "tg:katalog:0"}},
                }},
        })
}

func (m *Manager) sendBeli(ctx context.Context, b *bot.Bot, chatID int64, ref string) {
        m.mu.Lock()
        appURL := m.opts.AppURL
        m.mu.Unlock()
        if m.bridge == nil {
                m.sendText(chatID, "Database toko belum siap.")
                return
        }
        p, err := m.bridge.ProductDetail(ref)
        if err != nil || p == nil {
                m.sendText(chatID, "Produk \""+escapeHTML(ref)+"\" tidak ditemukan.")
                return
        }
        link := appURL + "/checkout/" + p.Slug
        text := fmt.Sprintf("<b>BELI: %s</b>\nHarga: <b>Rp %s</b>\n\nCheckout lewat web:\n%s\n\nBayar pakai QRIS (semua e-wallet/bank) atau saldo MOUNT STORE. Invoice aktif terbatas waktu.",
                escapeHTML(p.Name), formatMoney(p.Price), escapeHTML(link))
        _, _ = b.SendMessage(ctx, &bot.SendMessageParams{
                ChatID:    chatID,
                Text:      text,
                ParseMode: models.ParseModeHTML,
                ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
                        {{Text: "Buka Checkout Web", URL: link}},
                }},
        })
}

func (m *Manager) onMenu(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        admin := m.IsAdmin(chatID)
        text := "<b>MENU PERINTAH</b>\n\n" +
                "/start - banner &amp; menu utama\n/produk [kata kunci] - katalog\n/kategori - kategori produk\n" +
                "/item &lt;ref&gt; - detail produk\n/beli &lt;ref&gt; - checkout web\n/cek &lt;nomor&gt; - status pesanan\n/kontak - hubungi admin"
        if admin {
                text += "\n\n<b>ADMIN</b>\n/admin - panel admin\n/statistik - statistik toko\n/stok [ambang] - stok menipis\n" +
                        "/setstok &lt;ref&gt; &lt;jumlah&gt;\n/setharga &lt;ref&gt; &lt;harga&gt;\n/produkon|/produkoff &lt;ref&gt;\n" +
                        "/order [status] - order terbaru\n/invoice &lt;nomor&gt;\n/konfirmasi &lt;nomor&gt; - tandai lunas\n" +
                        "/cancelorder &lt;nomor&gt;\n/selesaikan &lt;nomor&gt; - selesaikan joki\n/broadcast &lt;teks&gt;\n" +
                        "/tgadmin list|add|del &lt;id&gt;\n/poll &lt;pertanyaan&gt;|opsi|opsi"
        }
        m.sendText(chatID, text)
}

func (m *Manager) onHelp(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.sendText(chatID, "<b>BANTUAN MOUNT STORE</b>\n\n"+
                "Cari produk: <code>/produk mobile legends</code>\n"+
                "Detail: <code>/item mobile-legends-86-diamond</code>\n"+
                "Checkout: <code>/beli mobile-legends-86-diamond</code>\n"+
                "Status pesanan: <code>/cek MST-12345</code>\n\n"+
                "Pembayaran QRIS diverifikasi otomatis; produk dikirim tanpa menunggu admin.\n"+
                "Butuh bantuan manusia? /kontak")
}

func (m *Manager) onKontak(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        m.mu.Lock()
        appURL := m.opts.AppURL
        m.mu.Unlock()
        m.sendText(chatID, "<b>KONTAK</b>\n\nWeb: "+escapeHTML(appURL)+"\n"+
                "Halaman kontak: "+escapeHTML(appURL+"/contact")+"\n\n"+
                "Sertakan nomor invoice (/cek &lt;nomor&gt;) agar admin cepat membantu.")
}

func (m *Manager) onID(ctx context.Context, b *bot.Bot, update *models.Update) {
        chatID := m.chatID(update)
        if chatID == 0 {
                return
        }
        text := fmt.Sprintf("Chat ID kamu: <code>%d</code>", chatID)
        if m.IsAdmin(chatID) {
                text += "\nStatus: <b>admin</b>"
        }
        if m.OwnerID() == 0 {
                m.SetOwnerID(chatID)
                text += "\nDisimpan sebagai <b>owner</b> (belum ada owner sebelumnya)."
        }
        m.sendText(chatID, text+"\n\nMasukkan ID ini di Control Center - Bot Telegram bila perlu.")
}

// onAnyText menangani teks tak dikenal + merekam chat grup (event grup).
func (m *Manager) onAnyText(ctx context.Context, b *bot.Bot, update *models.Update) {
        if update.Message == nil {
                return
        }
        chatID := m.chatID(update)
        m.recordKnownChat(chatID)
        if m.isGroup(&update.Message.Chat) {
                // Di grup hanya respons perintah; teks biasa diabaikan senyap.
                if strings.HasPrefix(update.Message.Text, "/") {
                        m.sendText(chatID, "Perintah tidak dikenal. Ketik /menu untuk daftar perintah.")
                }
                return
        }
        if strings.HasPrefix(update.Message.Text, "/") {
                m.sendText(chatID, "Perintah tidak dikenal. Ketik /menu untuk daftar perintah.")
        }
}

// recordKnownChat menyimpan chat yang pernah berinteraksi (untuk broadcast).
func (m *Manager) recordKnownChat(chatID int64) {
        if chatID == 0 || m.settings == nil {
                return
        }
        current := m.settings.String("telegram_known_chats", "")
        for _, part := range strings.Split(current, ",") {
                if parseID(part) == chatID {
                        return
                }
        }
        parts := strings.Split(strings.Trim(current, ","), ",")
        if current == "" {
                parts = nil
        }
        parts = append(parts, strconv.FormatInt(chatID, 10))
        if len(parts) > 500 {
                parts = parts[len(parts)-500:]
        }
        _ = m.settings.Set("telegram_known_chats", strings.Join(parts, ","))
}

// KnownChats mengembalikan daftar chat tersimpan.
func (m *Manager) KnownChats() []int64 {
        if m.settings == nil {
                return nil
        }
        return parseIDList(m.settings.String("telegram_known_chats", ""))
}

func formatMoney(value int64) string {
        digits := strconv.FormatInt(value, 10)
        var out []byte
        count := 0
        for i := len(digits) - 1; i >= 0; i-- {
                out = append(out, digits[i])
                count++
                if count%3 == 0 && i > 0 {
                        out = append(out, '.')
                }
        }
        for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
                out[i], out[j] = out[j], out[i]
        }
        return string(out)
}

func escapeHTML(s string) string {
        r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
        return r.Replace(s)
}

func jokiDetails(customerData string) string {
        if strings.TrimSpace(customerData) == "" {
                return ""
        }
        var data map[string]string
        if err := jsonUnmarshal(customerData, &data); err != nil {
                return ""
        }
        labels := map[string]string{
                "id": "Data Akun", "other_id": "Password", "more_id": "Login Via",
                "user_id": "User ID", "zone_id": "Zone ID", "phone": "No. HP",
                "whatsapp": "WhatsApp", "wa": "WhatsApp", "guest_email": "Email",
                "guest_phone": "No. HP",
        }
        var sb strings.Builder
        sb.WriteString("\n<b>DATA JOKI:</b>\n")
        for _, key := range []string{"id", "other_id", "more_id", "user_id", "zone_id", "phone", "whatsapp", "wa", "guest_email", "guest_phone"} {
                if value := strings.TrimSpace(data[key]); value != "" {
                        label := labels[key]
                        if label == "" {
                                label = key
                        }
                        fmt.Fprintf(&sb, "- %s: <code>%s</code>\n", escapeHTML(label), escapeHTML(truncateString(value, 60)))
                }
        }
        return sb.String()
}

func truncateString(value string, limit int) string {
        if len(value) <= limit {
                return value
        }
        return value[:limit]
}

func nowWIB() string {
        return time.Now().In(time.FixedZone("WIB", 7*3600)).Format("02 Jan 15:04")
}
