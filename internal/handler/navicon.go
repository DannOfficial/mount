package handler

import "html/template"

var navIconPaths = map[string]string{
	"help":     `<path d="M12 2a7 7 0 0 0-7 7c0 2.9-1 4.4-2 5.5-.6.6-.2 1.5.7 1.5h16.6c.9 0 1.3-.9.7-1.5-1-1.1-2-2.6-2-5.5a7 7 0 0 0-7-7Z"/><path d="M9.5 19a2.5 2.5 0 0 0 5 0"/>`,
	"contact":  `<path d="M4 5a2 2 0 0 1 2-2h2l2 4-2 1a12 12 0 0 0 6 6l1-2 4 2v2a2 2 0 0 1-2 2A16 16 0 0 1 4 5Z"/>`,
	"home":     `<path d="M3 10.5 12 3l9 7.5V21h-6v-6h-6v6H3z"/>`,
	"products": `<path d="M4 5h16l1.5 4H2.5L4 5Zm0 6h16v11H4z"/><path d="M9.5 11h5v5h-5z"/>`,
	"search":   `<path d="M11 4a7 7 0 1 0 4.2 12.6L20 21.4"/><path d="M11 4a7 7 0 0 0 0 14"/>`,
	"bell":     `<path d="M12 3a6 6 0 0 0-6 6c0 2.5-.8 3.8-1.7 4.7-.5.6-.1 1.3.6 1.3h14.2c.7 0 1.1-.7.6-1.3-.9-.9-1.7-2.2-1.7-4.7a6 6 0 0 0-6-6Z"/><path d="M9.8 18.5a2.4 2.4 0 0 0 4.4 0"/>`,
	"wallet":   `<path d="M3 7a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v1h2v3h-2v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M16 12h3v3h-3z"/>`,
	"user":     `<path d="M12 3a4 4 0 1 1 0 8 4 4 0 0 1 0-8Zm0 10c4.4 0 8 2.4 8 5.4V21H4v-2.6c0-3 3.6-5.4 8-5.4Z"/>`,
	"star":     `<path d="m12 3 2.7 5.6 6.1.8-4.5 4.2 1.1 6-5.4-3-5.4 3 1.1-6L3.2 9.4l6.1-.8z"/>`,
	"fire":     `<path d="M12 2c1 3-1 4-2 6 0 0 3-1 3-4 2 2 5 5 5 9a6 6 0 0 1-12 0c0-3 2-5 3-6 0 1 1 2 2 2 0-2 1-5 1-7Z"/>`,
	"tag":      `<path d="M3 12V4h8l9 9-8 8z"/><circle cx="8" cy="9" r="1.6"/>`,
	"gift":     `<path d="M4 10h16v11H4z"/><path d="M12 10v11M4 6h16v4H4zM12 6C9 6 7 4.5 7 3.5 7 2.5 8 2 9 2c2 0 3 2 3 4zm0 0c3 0 5-1.5 5-2.5C17 2.5 16 2 15 2c-2 0-3 2-3 4z"/>`,
	"cart":     `<path d="M3 4h3l2.5 12h10L21 8H7"/><circle cx="10" cy="20" r="1.6"/><circle cx="17" cy="20" r="1.6"/>`,
	"chart":    `<path d="M4 20V10M10 20V4M16 20v-8M22 20H2"/>`,
	"shield":   `<path d="M12 2 4 5v6c0 5 3.4 9.4 8 11 4.6-1.6 8-6 8-11V5z"/><path d="m8.5 11.5 2.5 2.5 4.5-4.5"/>`,
	"whatsapp": `<path d="M12 2a10 10 0 0 0-8.6 15L2 22l5.2-1.4A10 10 0 1 0 12 2Z"/><path d="M8.8 7.6c-.4 0-.9.2-1.2.5-.4.4-.9 1.2-.7 2.4.2 1.2 1.1 2.7 2.5 4.1 1.4 1.4 3 2.2 4.2 2.4 1.2.2 2-.3 2.4-.7.3-.3.5-.8.5-1.2 0-.2-.1-.4-.3-.5l-1.7-.8c-.2-.1-.4 0-.6.1l-.7.8c-.1.2-.3.2-.5.1a7 7 0 0 1-2.6-2.6c-.1-.2-.1-.4.1-.5l.8-.8c.1-.2.2-.4.1-.6l-.7-1.7c-.1-.2-.3-.3-.5-.3z"/>`,
	"game":     `<path d="M6 6h12a4 4 0 0 1 4 4v4a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4v-4a4 4 0 0 1 4-4Z"/><path d="M8 11v4M6 13h4M15.5 12.5h.01M17.5 14.5h.01"/>`,
	"voucher":  `<path d="M3 7a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v2a2 2 0 0 0 0 6v2a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-2a2 2 0 0 0 0-6z"/><path d="M14 8v8"/>`,
}
var navIconLabels = map[string]string{
	"help": "Bantuan", "contact": "Kontak", "home": "Beranda", "products": "Produk",
	"search": "Pencarian", "bell": "Notifikasi", "wallet": "Saldo", "user": "Akun",
	"star": "Unggulan", "fire": "Populer", "tag": "Diskon", "gift": "Hadiah",
	"cart": "Keranjang", "chart": "Statistik", "shield": "Keamanan",
	"whatsapp": "WhatsApp", "game": "Game", "voucher": "Voucher",
}

func validNavbarIcon(name string) bool {
	_, ok := navIconPaths[name]
	return ok
}
func navbarIconOptions() []map[string]string {
	names := []string{"help", "contact", "home", "products", "search", "bell", "wallet", "user", "star", "fire", "tag", "gift", "cart", "chart", "shield", "whatsapp", "game", "voucher"}
	out := make([]map[string]string, 0, len(names))
	for _, name := range names {
		out = append(out, map[string]string{"Value": name, "Label": navIconLabels[name]})
	}
	return out
}
func navIconSVG(name string) template.HTML {
	path, ok := navIconPaths[name]
	if !ok {
		return ""
	}
	return template.HTML(`<svg viewBox="0 0 24 24" aria-hidden="true">` + path + `</svg>`)
}
