package plugins

import (
	"fmt"
	"mountstore/internal/bot/bridge"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"strconv"
	"strings"
)

var mountStoreBridge *bridge.Bridge

func SetMountStore(b *bridge.Bridge)   { mountStoreBridge = b }
func MountStoreBridge() *bridge.Bridge { return mountStoreBridge }
func storeAdmin(c *commands.Context) bool {
	if mountStoreBridge == nil {
		return false
	}
	return c.IsOwner || c.IsAdmin || mountStoreBridge.IsStoreAdmin(c.Sender.User)
}
func registerMountStore(a *core.App, r *commands.Registry) {
	if a == nil || r == nil || mountStoreBridge == nil {
		return
	}
	b := mountStoreBridge
	register := func(name string, aliases []string, desc string, adminOnly bool, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Store", AdminOnly: adminOnly, Handler: fn})
	}
	register("produk", []string{"products", "katalog", "ms"}, "Katalog produk MOUNT STORE. Cari: produk <kata kunci> [halaman]", false, func(c *commands.Context) error {
		args := strings.Fields(strings.TrimSpace(c.RawArgs))
		page := 1
		query := ""
		if len(args) > 0 {
			if n, err := strconv.Atoi(args[len(args)-1]); err == nil && n > 0 && n <= 500 {
				page = n
				args = args[:len(args)-1]
			}
			query = strings.Join(args, " ")
		}
		items, total, err := b.SearchProducts(query, page, 10, false)
		if err != nil {
			return c.Reply("Gagal membaca katalog: " + err.Error())
		}
		var out strings.Builder
		if query != "" {
			fmt.Fprintf(&out, "*HASIL PENCARIAN: %s*\n", query)
		} else {
			out.WriteString("*KATALOG MOUNT STORE*\n")
		}
		if len(items) == 0 {
			out.WriteString("Produk tidak ditemukan.\nCoba kata kunci lain atau lihat .kategori")
			return c.Reply(out.String())
		}
		for _, p := range items {
			ref := shortRef(p)
			stock := "Tersedia"
			if p.Unlimited {
				stock = "Stok tak terbatas"
			} else if p.Stock <= 0 {
				stock = "Habis"
			} else if p.Stock < 10 {
				stock = fmt.Sprintf("Sisa %d", p.Stock)
			} else {
				stock = fmt.Sprintf("Stok %d", p.Stock)
			}
			fmt.Fprintf(&out, "\n*%s*\nRef: %s\nHarga: Rp %s | %s\n", p.Name, ref, bridge.FormatMoney(p.Price), stock)
		}
		pages := (total + 9) / 10
		fmt.Fprintf(&out, "\nTotal: %d produk | Halaman %d/%d\n", total, page, pages)
		if page < pages {
			fmt.Fprintf(&out, "Lanjut: %sproduk %s %d\n", c.Prefix, query, page+1)
		}
		out.WriteString("Detail produk: item <ref> | Beli: beli <ref>")
		return c.Reply(out.String())
	})
	register("item", []string{"detailproduk"}, "Detail satu produk berdasarkan ref (slug/kode)", false, func(c *commands.Context) error {
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: item <ref>\nContoh: item ml-86-diamond")
		}
		p, err := b.ProductDetail(ref)
		if err != nil {
			return c.Reply("Produk tidak ditemukan. Cari dulu dengan .produk <kata kunci>")
		}
		var out strings.Builder
		fmt.Fprintf(&out, "*%s*\n", p.Name)
		if p.Brand != "" {
			fmt.Fprintf(&out, "Brand: %s\n", p.Brand)
		}
		if p.Category != "" {
			fmt.Fprintf(&out, "Kategori: %s\n", p.Category)
		}
		fmt.Fprintf(&out, "Harga: *Rp %s*\n", bridge.FormatMoney(p.Price))
		if p.Unlimited {
			out.WriteString("Stok: tak terbatas\n")
		} else {
			fmt.Fprintf(&out, "Stok: %d\n", p.Stock)
		}
		fmt.Fprintf(&out, "Terjual: %d\n", p.Sold)
		if !p.Visible || p.Status != "active" {
			out.WriteString("Status: sedang disembunyikan\n")
		}
		out.WriteString("\nBeli: beli " + shortRef(*p))
		return c.Reply(out.String())
	})
	register("kategori", []string{"kategoristore"}, "Daftar kategori produk MOUNT STORE", false, func(c *commands.Context) error {
		items, err := b.Categories()
		if err != nil {
			return c.Reply("Gagal membaca kategori: " + err.Error())
		}
		var out strings.Builder
		out.WriteString("*KATEGORI MOUNT STORE*\n")
		n := 0
		for _, cat := range items {
			fmt.Fprintf(&out, "• %s (%d produk)\n", cat.Name, cat.Count)
			n++
		}
		if n == 0 {
			out.WriteString("Belum ada kategori.")
		} else {
			out.WriteString("\nFilter: produk <nama kategori>")
		}
		return c.Reply(out.String())
	})
	register("beli", nil, "Dapatkan tautan checkout produk di web MOUNT STORE", false, func(c *commands.Context) error {
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: beli <ref>\nContoh: beli ml-86-diamond")
		}
		p, err := b.ProductDetail(ref)
		if err != nil {
			return c.Reply("Produk tidak ditemukan. Cari dulu dengan .produk <kata kunci>")
		}
		return c.Reply(fmt.Sprintf("*%s*\nHarga: Rp %s\n\nCheckout & pembayaran (QRIS/DANA):\n%s/products/%s", p.Name, bridge.FormatMoney(p.Price), storeWebURL(b), p.Slug))
	})
	register("statistik", []string{"statsstore", "statistikstore"}, "Statistik penjualan MOUNT STORE (admin)", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		stats, err := b.StoreStats()
		if err != nil {
			return c.Reply("Gagal membaca statistik: " + err.Error())
		}
		var out strings.Builder
		out.WriteString("*STATISTIK MOUNT STORE*\n")
		fmt.Fprintf(&out, "Produk: %d aktif / %d total\n", stats["products_on"], stats["products"])
		fmt.Fprintf(&out, "Order hari ini: %d (lunas %d)\n", stats["orders_today"], stats["paid_today"])
		fmt.Fprintf(&out, "Pendapatan hari ini: Rp %s\n", bridge.FormatMoney(stats["revenue_today"]))
		fmt.Fprintf(&out, "Total pendapatan: Rp %s\n", bridge.FormatMoney(stats["revenue_total"]))
		fmt.Fprintf(&out, "Menunggu bayar: %d | Diproses: %d\n", stats["pending_orders"], stats["process_orders"])
		fmt.Fprintf(&out, "Gagal: %d | Pengguna: %d\n", stats["failed_orders"], stats["users"])
		return c.Reply(out.String())
	})
	register("stok", []string{"stokkurang"}, "Admin: produk dengan stok menipis. Format: stok [ambang]", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		threshold := 10
		if args := strings.Fields(c.RawArgs); len(args) > 0 {
			if n, err := strconv.Atoi(args[0]); err == nil && n >= 0 && n <= 1000 {
				threshold = n
			}
		}
		items, err := b.LowStock(threshold)
		if err != nil {
			return c.Reply("Gagal membaca stok: " + err.Error())
		}
		var out strings.Builder
		fmt.Fprintf(&out, "*PRODUK STOK ≤ %d*\n", threshold)
		if len(items) == 0 {
			out.WriteString("Semua stok aman.")
			return c.Reply(out.String())
		}
		for _, p := range items {
			fmt.Fprintf(&out, "\n• %s\n  %s — stok %d\n", p.Name, shortRef(p), p.Stock)
		}
		out.WriteString("\nIsi ulang: setstok <ref> <jumlah>")
		return c.Reply(out.String())
	})
	register("setstok", nil, "Admin: ubah stok produk. Format: setstok <ref> <jumlah>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref, n, ok := parseRefAmount(c.RawArgs)
		if !ok {
			return c.Reply("Format: setstok <ref> <jumlah>\nContoh: setstok ml-86-diamond 50")
		}
		p, err := b.UpdateStock(ref, n)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(fmt.Sprintf("Stok *%s* diubah menjadi %d.", p.Name, p.Stock))
	})
	register("setharga", nil, "Admin: ubah harga produk. Format: setharga <ref> <harga>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref, price, ok := parseRefAmount(c.RawArgs)
		if !ok {
			return c.Reply("Format: setharga <ref> <harga>\nContoh: setharga ml-86-diamond 19500")
		}
		p, err := b.UpdatePrice(ref, int64(price))
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(fmt.Sprintf("Harga *%s* diubah menjadi Rp %s.", p.Name, bridge.FormatMoney(p.Price)))
	})
	register("produkoff", nil, "Admin: sembunyikan produk dari storefront", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: produkoff <ref>")
		}
		p, err := b.ToggleProduct(ref)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		if p.Visible {
			return c.Reply("Produk sudah terlihat. Gunakan produkon/produkoff untuk mengubah.")
		}
		return c.Reply(fmt.Sprintf("Produk *%s* disembunyikan dari storefront.", p.Name))
	})
	register("produkon", nil, "Admin: tampilkan lagi produk di storefront", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: produkon <ref>")
		}
		p, err := b.ToggleProduct(ref)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		if !p.Visible {
			return c.Reply("Produk masih disembunyikan. Gunakan produkon/produkoff untuk mengubah.")
		}
		return c.Reply(fmt.Sprintf("Produk *%s* kini tampil di storefront.", p.Name))
	})
	register("order", []string{"orders", "orderlist", "transaksi"}, "Admin: order terbaru. Format: order [status] [jumlah]", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		status, limit := "", 8
		if args := strings.Fields(c.RawArgs); len(args) > 0 {
			switch strings.ToLower(args[0]) {
			case "pending", "menunggu":
				status, args = "pending", args[1:]
			case "paid", "lunas":
				status, args = "paid", args[1:]
			case "processing", "diproses":
				status, args = "processing", args[1:]
			case "completed", "selesai":
				status, args = "completed", args[1:]
			case "failed", "gagal":
				status, args = "failed", args[1:]
			case "cancelled", "dibatalkan":
				status, args = "cancelled", args[1:]
			case "expired", "kadaluarsa":
				status, args = "expired", args[1:]
			}
			if len(args) > 0 {
				if n, err := strconv.Atoi(args[0]); err == nil && n > 0 && n <= 30 {
					limit = n
				}
			}
		}
		items, err := b.RecentOrders(status, limit)
		if err != nil {
			return c.Reply("Gagal membaca order: " + err.Error())
		}
		var out strings.Builder
		title := "ORDER TERBARU"
		if status != "" {
			title = "ORDER: " + strings.ToUpper(status)
		}
		fmt.Fprintf(&out, "*%s*\n", title)
		if len(items) == 0 {
			out.WriteString("Belum ada order.")
			return c.Reply(out.String())
		}
		for _, o := range items {
			payMark := map[string]string{"paid": "LUNAS", "pending": "BELUM", "failed": "GAGAL", "expired": "EXPIRED", "cancelled": "BATAL"}[o.PaymentStatus]
			if payMark == "" {
				payMark = strings.ToUpper(o.PaymentStatus)
			}
			fmt.Fprintf(&out, "\n%s — Rp %s [%s]\n%s x%d — %s\n", o.Number, bridge.FormatMoney(o.Total), payMark, o.Product, o.Quantity, o.CreatedAt)
		}
		out.WriteString("\nDetail: invoice <nomor order>")
		return c.Reply(out.String())
	})
	register("invoice", []string{"orderinfo", "caripesanan"}, "Admin: detail satu order. Format: invoice <nomor>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: invoice <nomor order>")
		}
		o, err := b.OrderDetail(ref)
		if err != nil {
			return c.Reply("Order tidak ditemukan.")
		}
		var out strings.Builder
		fmt.Fprintf(&out, "*ORDER %s*\n", o.Number)
		fmt.Fprintf(&out, "Produk: %s x%d\n", o.Product, o.Quantity)
		fmt.Fprintf(&out, "Total: Rp %s\n", bridge.FormatMoney(o.Total))
		fmt.Fprintf(&out, "Status: %s | Pembayaran: %s\n", strings.ToUpper(o.Status), strings.ToUpper(o.PaymentStatus))
		if o.Destination != "" {
			fmt.Fprintf(&out, "Tujuan: %s\n", o.Destination)
		}
		if wa := o.CustomerWhatsApp(); wa != "" {
			fmt.Fprintf(&out, "WA pembeli: %s\n", wa)
		}
		fmt.Fprintf(&out, "Dibuat: %s\n", o.CreatedAt)
		if o.PaidAt != "" {
			fmt.Fprintf(&out, "Dibayar: %s\n", o.PaidAt)
		}
		if o.FailureReason != "" {
			fmt.Fprintf(&out, "Catatan gagal: %s\n", o.FailureReason)
		}
		out.WriteString("\nAksi: konfirmasi " + o.Number + " / cancelorder " + o.Number)
		return c.Reply(out.String())
	})
	register("konfirmasi", nil, "Admin: tandai order LUNAS dan proses ke supplier. Format: konfirmasi <nomor>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: konfirmasi <nomor order>")
		}
		msg, err := b.ConfirmOrder(ref)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(msg)
	})
	register("cancelorder", nil, "Admin: batalkan order yang belum lunas. Format: cancelorder <nomor>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: cancelorder <nomor order>")
		}
		msg, err := b.CancelOrder(ref, "dibatalkan dari bot WhatsApp")
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(msg)
	})
	register("selesaikan", nil, "Admin: tandai pesanan manual/joki selesai. Format: selesaikan <nomor> [info kirim]", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		parts := strings.Fields(c.RawArgs)
		if len(parts) < 1 {
			return c.Reply("Format: selesaikan <nomor order> [info pengiriman]")
		}
		ref := parts[0]
		info := strings.TrimSpace(strings.Join(parts[1:], " "))
		msg, err := b.CompleteOrder(ref, info)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(msg)
	})
	register("approve", nil, "Admin: setujui pesanan manual. Format: approve <nomor>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: approve <nomor order>")
		}
		msg, err := b.ApproveOrder(ref)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(msg)
	})
	register("tolak", nil, "Admin: tolak pesanan manual. Format: tolak <nomor> <alasan>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		parts := strings.Fields(c.RawArgs)
		if len(parts) < 2 {
			return c.Reply("Format: tolak <nomor order> <alasan>")
		}
		ref := parts[0]
		reason := strings.TrimSpace(strings.Join(parts[1:], " "))
		msg, err := b.RejectOrder(ref, reason)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(msg)
	})
	register("proses", nil, "Admin: mulai pengerjaan pesanan manual. Format: proses <nomor>", true, func(c *commands.Context) error {
		if !storeAdmin(c) {
			return c.Reply("Perintah ini hanya untuk admin store.")
		}
		ref := strings.TrimSpace(c.RawArgs)
		if ref == "" {
			return c.Reply("Format: proses <nomor order>")
		}
		msg, err := b.StartOrder(ref)
		if err != nil {
			return c.Reply("Gagal: " + err.Error())
		}
		return c.Reply(msg)
	})
}
func shortRef(p bridge.ProductRow) string {
	if p.Slug != "" {
		return p.Slug
	}
	if p.Code != "" {
		return p.Code
	}
	return p.ID
}
func storeWebURL(b *bridge.Bridge) string {
	if b != nil {
		if s := b.Snapshot(); s.BotName != "" {
			return "https://mountstore.id"
		}
	}
	return "https://mountstore.id"
}
func parseRefAmount(raw string) (string, int, bool) {
	parts := strings.Fields(strings.TrimSpace(raw))
	if len(parts) != 2 {
		return "", 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(parts[1], ".", ""))
	if err != nil || n < 0 {
		return "", 0, false
	}
	return parts[0], n, true
}
