package bridge

import (
        "context"
        "database/sql"
        "encoding/json"
        "errors"
        "fmt"
        "github.com/polymorfa/hypermeow/types"
        "log"
        "mountstore/internal/bot/core"
        "strconv"
        "strings"
        "sync"
        "sync/atomic"
        "time"
)

type Bridge struct {
        storePath string
        store     *sql.DB
        mu        sync.RWMutex
        app       *core.App
        status    Status
        adminMu   sync.RWMutex
        admins    []string
        notify    atomic.Bool
}
type Status struct {
        Enabled      bool      `json:"enabled"`
        Started      bool      `json:"started"`
        Connected    bool      `json:"connected"`
        Phone        string    `json:"phone"`
        PairingCode  string    `json:"pairing_code"`
        PairingKind  string    `json:"pairing_kind"`
        AuthMode     string    `json:"auth_mode"`
        LastError    string    `json:"last_error"`
        Commands     int       `json:"commands"`
        StartedAt    time.Time `json:"started_at"`
        LastChecked  time.Time `json:"last_checked"`
        BotName      string    `json:"bot_name"`
        Prefix       string    `json:"prefix"`
        Timezone     string    `json:"timezone"`
        NotifyAdmins bool      `json:"notify_admins"`
}
type ProductRow struct {
        ID        string
        Code      string
        Name      string
        Brand     string
        Category  string
        Price     int64
        Capital   int64
        Stock     int
        Unlimited bool
        Status    string
        Visible   bool
        Sold      int64
        Slug      string
}
type OrderRow struct {
        Number        string
        Status        string
        PaymentStatus string
        Total         int64
        Product       string
        Quantity      int
        Destination   string
        CustomerData  string
        FailureReason string
        CreatedAt     string
        PaidAt        string
        InvoiceURL    string
}

func Open(storePath string) (*Bridge, error) {
        db, err := sql.Open("sqlite", "file:"+strings.ReplaceAll(storePath, "\\", "/")+"?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(0)&_txlock=immediate")
        if err != nil {
                return nil, err
        }
        db.SetMaxOpenConns(2)
        db.SetConnMaxIdleTime(5 * time.Minute)
        if err := db.Ping(); err != nil {
                db.Close()
                return nil, err
        }
        br := &Bridge{storePath: storePath, store: db}
        br.notify.Store(true)
        return br, nil
}
func (b *Bridge) Close() error {
        if b == nil || b.store == nil {
                return nil
        }
        return b.store.Close()
}
func (b *Bridge) Store() *sql.DB {
        if b == nil {
                return nil
        }
        return b.store
}
func (b *Bridge) Attach(app *core.App) {
        if b == nil {
                return
        }
        b.mu.Lock()
        b.app = app
        b.mu.Unlock()
}
func (b *Bridge) App() *core.App {
        if b == nil {
                return nil
        }
        b.mu.RLock()
        defer b.mu.RUnlock()
        return b.app
}
func (b *Bridge) SetStatus(mutate func(*Status)) {
        if b == nil || mutate == nil {
                return
        }
        b.mu.Lock()
        mutate(&b.status)
        b.mu.Unlock()
}
func (b *Bridge) Snapshot() Status {
        if b == nil {
                return Status{}
        }
        b.mu.RLock()
        defer b.mu.RUnlock()
        return b.status
}
func (b *Bridge) SetExtraAdmins(numbers []string) {
        clean := NormalizeNumbers(numbers)
        b.adminMu.Lock()
        b.admins = clean
        b.adminMu.Unlock()
}
func (b *Bridge) SetNotifications(enabled bool) {
        if b == nil {
                return
        }
        b.notify.Store(enabled)
}
func (b *Bridge) NotificationsEnabled() bool {
        if b == nil {
                return false
        }
        return b.notify.Load()
}
func (b *Bridge) SettingsAdminNumbers() []string {
        if b == nil || b.store == nil {
                return nil
        }
        var raw string
        if err := b.store.QueryRow(`SELECT value FROM settings WHERE key='bot_admin_numbers'`).Scan(&raw); err != nil {
                return nil
        }
        return NormalizeNumbers(strings.Split(raw, ","))
}
func (b *Bridge) SettingsNotifications() (bool, bool) {
        if b == nil || b.store == nil {
                return true, false
        }
        var raw string
        if err := b.store.QueryRow(`SELECT value FROM settings WHERE key='bot_notifications'`).Scan(&raw); err != nil {
                return true, false
        }
        raw = strings.ToLower(strings.TrimSpace(raw))
        switch raw {
        case "0", "false", "off":
                return false, true
        case "1", "true", "on":
                return true, true
        }
        return true, false
}
func (b *Bridge) AdminNumbers() []string {
        seen := map[string]bool{}
        var out []string
        add := func(n string) {
                if n = digits(n); n != "" && !seen[n] {
                        seen[n] = true
                        out = append(out, n)
                }
        }
        if app := b.App(); app != nil {
                for _, n := range app.OwnerNumbers() {
                        add(n)
                }
        }
        b.adminMu.RLock()
        for _, n := range b.admins {
                add(n)
        }
        b.adminMu.RUnlock()
        return out
}
func (b *Bridge) IsStoreAdmin(number string) bool {
        if app := b.App(); app != nil && app.IsAdmin(number) {
                return true
        }
        target := digits(number)
        if target == "" {
                return false
        }
        for _, n := range b.AdminNumbers() {
                if n == target {
                        return true
                }
        }
        return false
}
func digits(s string) string {
        var b strings.Builder
        for _, r := range strings.TrimSpace(s) {
                if r >= '0' && r <= '9' {
                        b.WriteRune(r)
                }
        }
        return b.String()
}
func NormalizeNumbers(numbers []string) []string {
        seen := map[string]bool{}
        var out []string
        for _, raw := range numbers {
                n := digits(raw)
                if n == "" || len(n) < 8 || len(n) > 15 || seen[n] {
                        continue
                }
                seen[n] = true
                out = append(out, n)
        }
        return out
}
func (b *Bridge) Linked() bool {
        app := b.App()
        if app == nil || app.WA == nil || app.WA.Store == nil {
                return false
        }
        return app.WA.Store.ID != nil
}
func (b *Bridge) sendText(number, text string) error {
        app := b.App()
        if app == nil {
                return errors.New("bot WhatsApp belum aktif")
        }
        if !b.Linked() {
                return errors.New("bot belum tertaut ke nomor WhatsApp: tautkan lewat Admin Panel → Bot WhatsApp")
        }
        n := digits(number)
        if n == "" {
                return errors.New("nomor tidak valid")
        }
        jid, err := types.ParseJID(n + "@s.whatsapp.net")
        if err != nil || jid.User == "" {
                return fmt.Errorf("nomor %s tidak valid", number)
        }
        ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
        defer cancel()
        return app.SendText(ctx, jid, text)
}
func (b *Bridge) SendToNumber(number, text string) error {
        return b.sendText(number, text)
}
func (b *Bridge) SendToAdmins(text string) {
        if !b.Linked() {
                return
        }
        for _, n := range b.AdminNumbers() {
                if err := b.sendText(n, text); err != nil {
                        log.Printf("[BOT] kirim notif admin %s gagal: %v", n, err)
                }
        }
}
func (b *Bridge) OrderEvent(event, orderID string) {
        if b == nil || !b.notify.Load() {
                return
        }
        order, err := b.OrderDetailByID(orderID)
        if err != nil {
                log.Printf("[BOT] OrderEvent %s %s: %v", event, orderID, err)
                return
        }
        title, icon := eventTitle(event)
        if title == "" {
                return
        }
        customerWA := order.CustomerWhatsApp()
        product := order.Product
        if product == "" {
                product = "(produk dihapus)"
        }
        var msg strings.Builder
        fmt.Fprintf(&msg, "%s *%s*\n", icon, title)
        fmt.Fprintf(&msg, "Order: *%s*\n", order.Number)
        fmt.Fprintf(&msg, "Produk: %s", product)
        if order.Quantity > 1 {
                fmt.Fprintf(&msg, " x%d", order.Quantity)
        }
        fmt.Fprintf(&msg, "\nTotal: Rp %s\n", FormatMoney(order.Total))
        if order.Destination != "" {
                fmt.Fprintf(&msg, "Tujuan: %s\n", order.Destination)
        }
        // Pesanan joki: sertakan data login lengkap untuk owner bot.
        if strings.Contains(strings.ToLower(product), "joki") {
                if detail := jokiDataSummary(order.CustomerData); detail != "" {
                        msg.WriteString(detail)
                }
        }
        if order.Status != "" {
                fmt.Fprintf(&msg, "Status order: %s\n", strings.ToUpper(order.Status))
        }
        if order.PaymentStatus != "" {
                fmt.Fprintf(&msg, "Pembayaran: %s\n", strings.ToUpper(order.PaymentStatus))
        }
        if order.FailureReason != "" {
                fmt.Fprintf(&msg, "Catatan: %s\n", order.FailureReason)
        }
        msg.WriteString("\n_MOUNT STORE — notifikasi otomatis_")
        b.SendToAdmins(msg.String())
        if customerWA != "" {
                switch event {
                case "payment_success", "order_success", "order_failed", "topup_success":
                        customerMsg := strings.Replace(msg.String(), "\n_MOUNT STORE — notifikasi otomatis_", "\nTerima kasih sudah berbelanja di MOUNT STORE.", 1)
                        if err := b.sendText(customerWA, customerMsg); err != nil {
                                log.Printf("[BOT] kirim notif pembeli %s gagal: %v", customerWA, err)
                        }
                }
        }
}
func (b *Bridge) TestMessage(number string) error {
        return b.SendToNumber(number, "MOUNT STORE — pesan uji dari admin panel. Bot WhatsApp aktif.")
}
func (b *Bridge) NotifyBotOnline(name, phone string, commands int, startedAt time.Time) {
        if b == nil {
                return
        }
        var msg strings.Builder
        fmt.Fprintf(&msg, "*BOT WHATSAPP ONLINE*\n")
        fmt.Fprintf(&msg, "Bot: *%s*\n", name)
        if phone != "" {
                fmt.Fprintf(&msg, "Nomor: %s\n", phone)
        }
        fmt.Fprintf(&msg, "Perintah aktif: %d\n", commands)
        fmt.Fprintf(&msg, "Online sejak: %s WIB\n", startedAt.In(time.FixedZone("WIB", 7*3600)).Format("02 Jan 2006 15:04"))
        msg.WriteString("\nWebhook otomatis MOUNT STORE — bot siap menerima perintah.")
        b.SendToAdmins(msg.String())
}

type OrderActions struct {
        Confirm  func(orderID string) (string, error)
        Cancel   func(orderID string) (string, error)
        Complete func(orderID string) (string, error)
}

var orderActions atomic.Pointer[OrderActions]

func (b *Bridge) SetOrderActions(actions OrderActions) {
        orderActions.Store(&actions)
}
func (b *Bridge) ConfirmOrder(ref string) (string, error) {
        order, err := b.OrderDetail(ref)
        if err != nil {
                return "", errors.New("order tidak ditemukan")
        }
        actions := orderActions.Load()
        if actions == nil || actions.Confirm == nil {
                return "", errors.New("aksi konfirmasi belum tersedia")
        }
        if _, err := actions.Confirm(order.Number); err != nil {
                return "", err
        }
        return fmt.Sprintf("Order *%s* ditandai LUNAS dan masuk proses.\n%s", order.Number, order.Product), nil
}
func (b *Bridge) CancelOrder(ref string) (string, error) {
        order, err := b.OrderDetail(ref)
        if err != nil {
                return "", errors.New("order tidak ditemukan")
        }
        actions := orderActions.Load()
        if actions == nil || actions.Cancel == nil {
                return "", errors.New("aksi pembatalan belum tersedia")
        }
        if _, err := actions.Cancel(order.Number); err != nil {
                return "", err
        }
        return fmt.Sprintf("Order *%s* dibatalkan.", order.Number), nil
}
func (b *Bridge) CompleteOrder(ref string) (string, error) {
        order, err := b.OrderDetail(ref)
        if err != nil {
                return "", errors.New("order tidak ditemukan")
        }
        actions := orderActions.Load()
        if actions == nil || actions.Complete == nil {
                return "", errors.New("aksi penyelesaian belum tersedia")
        }
        if _, err := actions.Complete(order.Number); err != nil {
                return "", err
        }
        return fmt.Sprintf("Order *%s* ditandai SELESAI.", order.Number), nil
}
func eventTitle(event string) (title, icon string) {
        switch event {
        case "order_created":
                return "PESANAN BARU", "🛒"
        case "payment_success":
                return "PEMBAYARAN BERHASIL", "✅"
        case "order_processing":
                return "PESANAN DIPROSES", "⏳"
        case "order_success":
                return "PESANAN SELESAI", "🎉"
        case "order_failed":
                return "PESANAN GAGAL", "❌"
        case "order_expired":
                return "PESANAN KEDALUWARSA", "⌛"
        case "order_cancelled":
                return "PESANAN DIBATALKAN", "🚫"
        case "topup_success":
                return "TOP UP SALDO BERHASIL", "💰"
        }
        return "", ""
}
func (b *Bridge) SearchProducts(query string, page, perPage int, admin bool) ([]ProductRow, int, error) {
        if perPage < 1 || perPage > 20 {
                perPage = 10
        }
        if page < 1 {
                page = 1
        }
        where := "deleted_at IS NULL"
        args := []interface{}{}
        if !admin {
                where += " AND visible=1 AND status='active'"
        }
        if q := strings.TrimSpace(query); q != "" {
                where += " AND (lower(name) LIKE ? OR lower(brand) LIKE ? OR lower(code) LIKE ? OR lower(brand_slug) LIKE ?)"
                like := "%" + strings.ToLower(q) + "%"
                args = append(args, like, like, like, like)
        }
        var total int
        if err := b.store.QueryRow("SELECT COUNT(*) FROM products WHERE "+where, args...).Scan(&total); err != nil {
                return nil, 0, err
        }
        order := "popular DESC, sold DESC, name ASC"
        if strings.TrimSpace(query) != "" {
                order = "name ASC"
        }
        rows, err := b.store.Query(
                "SELECT id,code,name,COALESCE(brand,''),COALESCE((SELECT c.name FROM categories c WHERE c.id=products.category_id),''),selling_price,capital_price,stock,unlimited_stock,status,visible,sold,slug FROM products WHERE "+where+
                        " ORDER BY "+order+" LIMIT ? OFFSET ?",
                append(args, perPage, (page-1)*perPage)...)
        if err != nil {
                return nil, 0, err
        }
        defer rows.Close()
        var list []ProductRow
        for rows.Next() {
                var p ProductRow
                if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Brand, &p.Category, &p.Price, &p.Capital, &p.Stock, &p.Unlimited, &p.Status, &p.Visible, &p.Sold, &p.Slug); err != nil {
                        return nil, 0, err
                }
                list = append(list, p)
        }
        return list, total, rows.Err()
}
func (b *Bridge) ProductDetail(ref string) (*ProductRow, error) {
        ref = strings.TrimSpace(ref)
        if ref == "" {
                return nil, errors.New("referensi produk kosong")
        }
        p := &ProductRow{}
        err := b.store.QueryRow(
                "SELECT id,code,name,COALESCE(brand,''),COALESCE((SELECT c.name FROM categories c WHERE c.id=products.category_id),''),selling_price,capital_price,stock,unlimited_stock,status,visible,sold,slug FROM products WHERE deleted_at IS NULL AND (id=? OR slug=? OR code=?) LIMIT 1",
                ref, strings.ToLower(ref), ref,
        ).Scan(&p.ID, &p.Code, &p.Name, &p.Brand, &p.Category, &p.Price, &p.Capital, &p.Stock, &p.Unlimited, &p.Status, &p.Visible, &p.Sold, &p.Slug)
        if err != nil {
                return nil, err
        }
        return p, nil
}
func (b *Bridge) Categories() ([]CategoryRow, error) {
        rows, err := b.store.Query(`SELECT c.name, c.slug, COUNT(p.id) FROM categories c LEFT JOIN products p ON p.category_id=c.id AND p.deleted_at IS NULL AND p.visible=1 AND p.status='active' WHERE c.deleted_at IS NULL AND c.active=1 GROUP BY c.id ORDER BY c.sort_order, c.name`)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        var list []CategoryRow
        for rows.Next() {
                var item CategoryRow
                if err := rows.Scan(&item.Name, &item.Slug, &item.Count); err != nil {
                        return nil, err
                }
                list = append(list, item)
        }
        return list, rows.Err()
}

type CategoryRow struct {
        Name  string
        Slug  string
        Count int
}

func (b *Bridge) LowStock(threshold int) ([]ProductRow, error) {
        if threshold < 0 || threshold > 1000 {
                threshold = 10
        }
        rows, err := b.store.Query(
                "SELECT id,code,name,COALESCE(brand,''),'',selling_price,capital_price,stock,unlimited_stock,status,visible,sold,slug FROM products WHERE deleted_at IS NULL AND unlimited_stock=0 AND visible=1 AND status='active' AND stock<=? ORDER BY stock ASC LIMIT 25", threshold)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        var list []ProductRow
        for rows.Next() {
                var p ProductRow
                if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Brand, &p.Category, &p.Price, &p.Capital, &p.Stock, &p.Unlimited, &p.Status, &p.Visible, &p.Sold, &p.Slug); err != nil {
                        return nil, err
                }
                list = append(list, p)
        }
        return list, rows.Err()
}
func (b *Bridge) UpdateStock(ref string, stock int) (*ProductRow, error) {
        p, err := b.ProductDetail(ref)
        if err != nil {
                return nil, err
        }
        if stock < 0 || stock > 1_000_000 {
                return nil, errors.New("stok harus 0 - 1.000.000")
        }
        if _, err := b.store.Exec("UPDATE products SET stock=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", stock, p.ID); err != nil {
                return nil, err
        }
        p.Stock = stock
        return p, nil
}
func (b *Bridge) UpdatePrice(ref string, price int64) (*ProductRow, error) {
        p, err := b.ProductDetail(ref)
        if err != nil {
                return nil, err
        }
        if price < 0 || price > 1_000_000_000 {
                return nil, errors.New("harga harus 0 - 1 miliar")
        }
        if _, err := b.store.Exec("UPDATE products SET selling_price=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", price, p.ID); err != nil {
                return nil, err
        }
        p.Price = price
        return p, nil
}
func (b *Bridge) ToggleProduct(ref string) (*ProductRow, error) {
        p, err := b.ProductDetail(ref)
        if err != nil {
                return nil, err
        }
        if p.Visible {
                if _, err := b.store.Exec("UPDATE products SET visible=0, updated_at=CURRENT_TIMESTAMP WHERE id=?", p.ID); err != nil {
                        return nil, err
                }
                p.Visible = false
        } else {
                if _, err := b.store.Exec("UPDATE products SET visible=1, status='active', updated_at=CURRENT_TIMESTAMP WHERE id=?", p.ID); err != nil {
                        return nil, err
                }
                p.Visible = true
                p.Status = "active"
        }
        return p, nil
}

const orderSelect = "SELECT o.order_number,o.status,o.payment_status,o.total,COALESCE(p.name,'(produk dihapus)'),o.quantity,COALESCE(o.destination,''),COALESCE(o.customer_data,'{}'),COALESCE(o.failure_reason,''),datetime(o.created_at),COALESCE(datetime(o.paid_at),''),COALESCE((SELECT pm.invoice_url FROM payments pm WHERE pm.order_id=o.id),'') FROM orders o LEFT JOIN products p ON p.id=o.product_id"

func scanOrder(scanner interface{ Scan(...interface{}) error }) (*OrderRow, error) {
        o := &OrderRow{}
        err := scanner.Scan(&o.Number, &o.Status, &o.PaymentStatus, &o.Total, &o.Product, &o.Quantity, &o.Destination, &o.CustomerData, &o.FailureReason, &o.CreatedAt, &o.PaidAt, &o.InvoiceURL)
        if err != nil {
                return nil, err
        }
        return o, nil
}
func (b *Bridge) RecentOrders(status string, limit int) ([]OrderRow, error) {
        if limit < 1 || limit > 30 {
                limit = 10
        }
        query := orderSelect
        args := []interface{}{}
        switch status {
        case "pending":
                query += " WHERE o.status='pending_payment'"
        case "paid", "processing", "completed", "failed", "cancelled", "expired":
                query += " WHERE o.status=?"
                args = append(args, status)
        }
        query += " ORDER BY o.created_at DESC LIMIT ?"
        args = append(args, limit)
        rows, err := b.store.Query(query, args...)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        var list []OrderRow
        for rows.Next() {
                o, err := scanOrder(rows)
                if err != nil {
                        return nil, err
                }
                list = append(list, *o)
        }
        return list, rows.Err()
}
func (b *Bridge) OrderDetail(ref string) (*OrderRow, error) {
        ref = strings.TrimSpace(ref)
        if ref == "" {
                return nil, errors.New("nomor order kosong")
        }
        row := b.store.QueryRow(orderSelect+" WHERE o.order_number=? OR o.id=? ORDER BY o.created_at DESC LIMIT 1", strings.ToUpper(ref), ref)
        return scanOrder(row)
}
func (b *Bridge) OrderDetailByID(id string) (*OrderRow, error) {
        row := b.store.QueryRow(orderSelect+" WHERE o.id=?", id)
        return scanOrder(row)
}
func (o *OrderRow) CustomerWhatsApp() string {
        if o == nil {
                return ""
        }
        var data map[string]string
        if err := json.Unmarshal([]byte(o.CustomerData), &data); err != nil {
                return ""
        }
        for _, key := range []string{"whatsapp", "wa", "phone", "contact", "kontak"} {
                if v := digits(data[key]); len(v) >= 8 && len(v) <= 15 {
                        if strings.HasPrefix(v, "0") {
                                v = "62" + v[1:]
                        }
                        return v
                }
        }
        return ""
}
func (b *Bridge) StoreStats() (map[string]int64, error) {
        stats := map[string]int64{}
        queries := map[string]string{
                "products":       "SELECT COUNT(*) FROM products WHERE deleted_at IS NULL",
                "products_on":    "SELECT COUNT(*) FROM products WHERE deleted_at IS NULL AND visible=1 AND status='active'",
                "orders_today":   "SELECT COUNT(*) FROM orders WHERE date(created_at)=date('now')",
                "paid_today":     "SELECT COUNT(*) FROM orders WHERE payment_status='paid' AND date(paid_at)=date('now')",
                "revenue_today":  "SELECT COALESCE(SUM(total),0) FROM orders WHERE payment_status='paid' AND status IN ('processing','completed') AND date(paid_at)=date('now')",
                "revenue_total":  "SELECT COALESCE(SUM(total),0) FROM orders WHERE payment_status='paid' AND status IN ('processing','completed')",
                "pending_orders": "SELECT COUNT(*) FROM orders WHERE status='pending_payment'",
                "process_orders": "SELECT COUNT(*) FROM orders WHERE status='processing'",
                "failed_orders":  "SELECT COUNT(*) FROM orders WHERE status='failed'",
                "users":          "SELECT COUNT(*) FROM users WHERE deleted_at IS NULL",
        }
        for key, q := range queries {
                var value int64
                if err := b.store.QueryRow(q).Scan(&value); err != nil {
                        return nil, err
                }
                stats[key] = value
        }
        return stats, nil
}
func FormatMoney(n int64) string {
        negative := n < 0
        if negative {
                n = -n
        }
        s := strconv.FormatInt(n, 10)
        var parts []string
        for len(s) > 3 {
                parts = append([]string{s[len(s)-3:]}, parts...)
                s = s[:len(s)-3]
        }
        parts = append([]string{s}, parts...)
        out := strings.Join(parts, ".")
        if negative {
                return "-" + out
        }
        return out
}

// jokiDataSummary merapikan data akun joki (customer_data JSON) menjadi
// ringkasan WhatsApp untuk owner: User ID, Zone ID, login, password, catatan.
func jokiDataSummary(customerData string) string {
	if strings.TrimSpace(customerData) == "" {
		return ""
	}
	var data map[string]string
	if err := json.Unmarshal([]byte(customerData), &data); err != nil {
		return ""
	}
	labels := map[string]string{
		"id": "Data Akun", "other_id": "Password", "more_id": "Login Via",
		"user_id": "User ID", "zone_id": "Zone ID", "phone": "No. HP",
		"whatsapp": "WhatsApp", "wa": "WhatsApp", "guest_email": "Email",
		"guest_phone": "No. HP", "note": "Catatan",
	}
	var sb strings.Builder
	sb.WriteString("\n*DATA JOKI:*\n")
	found := false
	for _, key := range []string{"user_id", "zone_id", "id", "other_id", "more_id", "phone", "whatsapp", "wa", "guest_email", "guest_phone", "note"} {
		if value := strings.TrimSpace(data[key]); value != "" {
			label := labels[key]
			if label == "" {
				label = key
			}
			fmt.Fprintf(&sb, "- %s: %s\n", label, truncateRunes(value, 80))
			found = true
		}
	}
	if !found {
		return ""
	}
	return sb.String()
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
