package plugins

import (
	"fmt"
	"strings"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// Plugin store: alur daftar (list) generik untuk chat. Perintah katalog,
// produk, order, dan manajemen produk STORE asli kini memakai database
// mount_store.db lewat plugin mountstore (plugins/mountstore.go).
func registerStore(a *core.App, r *commands.Registry) {
	if a == nil || a.DB == nil {
		return
	}
	register := func(name string, aliases []string, desc string, owner bool, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Store", OwnerOnly: owner, Handler: fn})
	}

	// --- Store list / proses / done workflow ---
	// store_lists(chat, key, value, status) is created by the DB migration.
	// status values: LIST (item available for ordering), PROSES (in progress),
	// DONE (finished). Powers the addlist/setlist/dellist/list/setdone/done/proses
	// workflow that shop-owner bots typically expose.
	register("addlist", nil, "Tambah item ke daftar store (owner). Format: key|value", true, func(c *commands.Context) error {
		arg := strings.TrimSpace(c.RawArgs)
		if arg == "" || !strings.Contains(arg, "|") {
			return c.Reply("Format: .addlist <key>|<value>\nContoh: .addlist jam|08:00 open")
		}
		parts := strings.SplitN(arg, "|", 2)
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if key == "" {
			return c.Reply("Key tidak boleh kosong.")
		}
		_, e := a.DB.Exec(`INSERT INTO store_lists(chat,key,value,status) VALUES(?,?,?,'LIST') ON CONFLICT(chat,key) DO UPDATE SET value=excluded.value, status='LIST', updated_at=CURRENT_TIMESTAMP`, c.Chat.String(), key, val)
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Item '%s' ditambahkan ke daftar store.", key))
	})
	register("setlist", nil, "Ubah nilai item daftar store (owner). Format: key|value", true, func(c *commands.Context) error {
		arg := strings.TrimSpace(c.RawArgs)
		if arg == "" || !strings.Contains(arg, "|") {
			return c.Reply("Format: .setlist <key>|<value>")
		}
		parts := strings.SplitN(arg, "|", 2)
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if key == "" {
			return c.Reply("Key tidak boleh kosong.")
		}
		res, e := a.DB.Exec(`UPDATE store_lists SET value=?, updated_at=CURRENT_TIMESTAMP WHERE chat=? AND key=?`, val, c.Chat.String(), key)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return c.Reply("Item tidak ditemukan. Gunakan .addlist untuk menambah.")
		}
		return c.Reply(fmt.Sprintf("Item '%s' diperbarui.", key))
	})
	register("dellist", nil, "Hapus item dari daftar store (owner). Format: key", true, func(c *commands.Context) error {
		key := strings.TrimSpace(c.RawArgs)
		if key == "" {
			return c.Reply("Format: .dellist <key>")
		}
		res, e := a.DB.Exec(`DELETE FROM store_lists WHERE chat=? AND key=?`, c.Chat.String(), key)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return c.Reply("Item tidak ditemukan.")
		}
		return c.Reply(fmt.Sprintf("Item '%s' dihapus.", key))
	})
	register("list", []string{"storelist", "daftar"}, "Tampilkan daftar store untuk chat ini", false, func(c *commands.Context) error {
		rows, e := a.DB.Query(`SELECT key,value,status FROM store_lists WHERE chat=? ORDER BY id`, c.Chat.String())
		if e != nil {
			return e
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString("*DAFTAR STORE*\n")
		n := 0
		for rows.Next() {
			var key, val, status string
			if e = rows.Scan(&key, &val, &status); e != nil {
				return e
			}
			mark := ""
			switch strings.ToUpper(status) {
			case "PROSES":
				mark = " [proses]"
			case "DONE":
				mark = " [done]"
			}
			fmt.Fprintf(&b, "• %s%s\n  %s\n", key, mark, val)
			n++
		}
		if n == 0 {
			b.WriteString("Belum ada item pada daftar store. Owner: .addlist <key>|<value>")
		}
		return c.Reply(b.String())
	})
	register("setdone", nil, "Tandai item daftar sebagai selesai (owner). Format: key", true, func(c *commands.Context) error {
		key := strings.TrimSpace(c.RawArgs)
		if key == "" {
			return c.Reply("Format: .setdone <key>")
		}
		res, e := a.DB.Exec(`UPDATE store_lists SET status='DONE', updated_at=CURRENT_TIMESTAMP WHERE chat=? AND key=?`, c.Chat.String(), key)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return c.Reply("Item tidak ditemukan.")
		}
		return c.Reply(fmt.Sprintf("Item '%s' ditandai selesai.", key))
	})
	register("done", nil, "Alias setdone: tandai item daftar selesai", true, func(c *commands.Context) error {
		key := strings.TrimSpace(c.RawArgs)
		if key == "" {
			return c.Reply("Format: .done <key>")
		}
		res, e := a.DB.Exec(`UPDATE store_lists SET status='DONE', updated_at=CURRENT_TIMESTAMP WHERE chat=? AND key=?`, c.Chat.String(), key)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return c.Reply("Item tidak ditemukan.")
		}
		return c.Reply(fmt.Sprintf("Item '%s' selesai.", key))
	})
	register("proses", nil, "Tandai item daftar sedang diproses (owner). Format: key", true, func(c *commands.Context) error {
		key := strings.TrimSpace(c.RawArgs)
		if key == "" {
			return c.Reply("Format: .proses <key>")
		}
		res, e := a.DB.Exec(`UPDATE store_lists SET status='PROSES', updated_at=CURRENT_TIMESTAMP WHERE chat=? AND key=?`, c.Chat.String(), key)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return c.Reply("Item tidak ditemukan.")
		}
		return c.Reply(fmt.Sprintf("Item '%s' sekarang diproses.", key))
	})
}
