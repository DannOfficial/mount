package plugins

import (
	"database/sql"
	"fmt"
	"math/rand"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"strings"
	"time"
)

func registerRPG(a *core.App, r *commands.Registry) {
	if a == nil || a.DB == nil {
		return
	}
	if err := ensureRPGSchema(a.DB); err != nil {
		a.LogPluginEvent("schema", "rpg", err)
		return
	}

	register := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "RPG", Handler: fn})
	}
	register("profile", []string{"me", "rpg"}, "Profil, level, XP, energi dan saldo RPG", func(c *commands.Context) error {
		if err := ensureRPGUser(a.DB, c.Sender.String()); err != nil {
			return err
		}
		var xp, level, coins, energy int
		var lastDaily string
		err := a.DB.QueryRow(`SELECT xp,level,coins,energy,last_daily FROM profiles WHERE jid=?`, c.Sender.String()).Scan(&xp, &level, &coins, &energy, &lastDaily)
		if err != nil {
			return err
		}
		return c.Reply(fmt.Sprintf("*PETUALANG PROFILE*\nID: %s\nLevel: %d\nXP: %d / %d\nCoins: %d\nEnergi: %d/100\nDaily: %s", c.Sender.String(), level, xp, level*100, coins, energy, dailyStatus(lastDaily, a.Now())))
	})
	register("daily", []string{"claim"}, "Klaim hadiah harian", func(c *commands.Context) error {
		jid := c.Sender.String()
		today := a.Now().Format("2006-01-02")
		if err := ensureRPGUser(a.DB, jid); err != nil {
			return err
		}
		tx, err := a.DB.BeginTx(c.Context, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var last string
		if err = tx.QueryRow(`SELECT last_daily FROM profiles WHERE jid=?`, jid).Scan(&last); err != nil {
			return err
		}
		if last == today {
			return c.Reply("Hadiah harian sudah diklaim. Kembali besok!")
		}
		coins := 250 + rand.Intn(151)
		if _, err = tx.Exec(`UPDATE profiles SET coins=coins+?,xp=xp+40,energy=100,last_daily=? WHERE jid=?`, coins, today, jid); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return c.Reply(fmt.Sprintf("*DAILY REWARD*\n+%d coins\n+40 XP\nEnergi dipulihkan menjadi 100.", coins))
	})
	register("work", []string{"kerja"}, "Bekerja untuk mendapatkan coins dan XP (cooldown 30 menit)", func(c *commands.Context) error {
		return rpgAction(a, c, "last_work", 30, 10, 80, 15, 35, "Shift selesai")
	})
	register("hunt", []string{"berburu"}, "Berburu monster untuk loot dan XP (cooldown 20 menit)", func(c *commands.Context) error {
		return rpgAction(a, c, "last_hunt", 20, 20, 95, 25, 50, "Perburuan selesai")
	})
	register("fish", []string{"mancing"}, "Memancing untuk mendapatkan coins dan XP (cooldown 10 menit)", func(c *commands.Context) error {
		return rpgAction(a, c, "last_fish", 10, 5, 55, 10, 25, "Hasil memancing")
	})
	register("mine", []string{"menambang"}, "Menambang untuk mendapatkan coins dan XP (cooldown 25 menit)", func(c *commands.Context) error {
		return rpgAction(a, c, "last_mine", 25, 15, 75, 20, 40, "Hasil tambang")
	})
	register("train", []string{"latih"}, "Latihan untuk memperoleh XP (cooldown 5 menit)", func(c *commands.Context) error {
		return rpgAction(a, c, "last_train", 5, 0, 0, 15, 30, "Latihan selesai")
	})
	register("inventory", []string{"inv", "tas"}, "Lihat inventaris hasil petualangan", func(c *commands.Context) error {
		rows, err := a.DB.Query(`SELECT item,quantity FROM rpg_inventory WHERE jid=? ORDER BY item`, c.Sender.String())
		if err != nil {
			return err
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString("*INVENTARIS*\n")
		n := 0
		for rows.Next() {
			var item string
			var qty int
			if err = rows.Scan(&item, &qty); err != nil {
				return err
			}
			fmt.Fprintf(&b, "• %s × %d\n", item, qty)
			n++
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if n == 0 {
			b.WriteString("Tas masih kosong. Coba .hunt, .fish, atau .mine.")
		}
		return c.Reply(b.String())
	})
	register("leaderboard", []string{"toprpg", "toplevel"}, "10 petualang dengan level tertinggi", func(c *commands.Context) error {
		rows, err := a.DB.Query(`SELECT jid,level,xp,coins FROM profiles ORDER BY level DESC,xp DESC,coins DESC LIMIT 10`)
		if err != nil {
			return err
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString("*RPG LEADERBOARD*\n")
		i := 0
		for rows.Next() {
			var jid string
			var level, xp, coins int
			if err = rows.Scan(&jid, &level, &xp, &coins); err != nil {
				return err
			}
			i++
			fmt.Fprintf(&b, "%d. %s — Lv.%d | %d XP | %d coins\n", i, maskJID(jid), level, xp, coins)
		}
		return c.Reply(b.String())
	})
}

func ensureRPGSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS rpg_inventory(jid TEXT NOT NULL,item TEXT NOT NULL,quantity INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(jid,item))`); err != nil {
		return err
	}
	cols := map[string]string{"energy": "INTEGER NOT NULL DEFAULT 100", "last_work": "TEXT NOT NULL DEFAULT ''", "last_hunt": "TEXT NOT NULL DEFAULT ''", "last_fish": "TEXT NOT NULL DEFAULT ''", "last_mine": "TEXT NOT NULL DEFAULT ''", "last_train": "TEXT NOT NULL DEFAULT ''"}
	for col, def := range cols {
		if err := ensureColumnPlugin(db, "profiles", col, def); err != nil {
			return err
		}
	}
	return nil
}
func ensureColumnPlugin(db *sql.DB, table, col, def string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dv any
		if err = rows.Scan(&cid, &name, &typ, &notnull, &dv, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == col {
			found = true
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + def)
	return err
}
func ensureRPGUser(db *sql.DB, jid string) error {
	_, err := db.Exec(`INSERT OR IGNORE INTO profiles(jid) VALUES(?)`, jid)
	return err
}
func dailyStatus(last string, now time.Time) string {
	if last == now.Format("2006-01-02") {
		return "sudah diklaim"
	}
	return "tersedia"
}
func rpgAction(a *core.App, c *commands.Context, column string, cooldown, energyCost, energyMax, xpMin, xpMax int, label string) error {
	jid := c.Sender.String()
	if err := ensureRPGUser(a.DB, jid); err != nil {
		return err
	}
	tx, err := a.DB.BeginTx(c.Context, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var last string
	var energy int
	if err = tx.QueryRow(`SELECT `+column+`,energy FROM profiles WHERE jid=?`, jid).Scan(&last, &energy); err != nil {
		return err
	}
	now := a.Now()
	if last != "" {
		if t, e := time.Parse(time.RFC3339, last); e == nil {
			remain := time.Until(t.Add(time.Duration(cooldown) * time.Minute))
			if remain > 0 {
				return c.Reply(fmt.Sprintf("Tunggu %s sebelum mencoba lagi.", remain.Round(time.Second)))
			}
		}
	}
	if energy < energyCost {
		return c.Reply(fmt.Sprintf("Energi tidak cukup (%d/%d). Klaim .daily untuk memulihkan energi.", energy, energyCost))
	}
	xp := xpMin
	if xpMax > xpMin {
		xp += rand.Intn(xpMax - xpMin + 1)
	}
	coins := 0
	if energyMax > 0 {
		coins = energyMax + rand.Intn(energyMax/2+1)
	}
	newEnergy := energy - energyCost
	if newEnergy < 0 {
		newEnergy = 0
	}
	_, err = tx.Exec(`UPDATE profiles SET xp=xp+?,coins=coins+?,energy=?,`+column+`=? WHERE jid=?`, xp, coins, newEnergy, now.Format(time.RFC3339), jid)
	if err != nil {
		return err
	}
	if err = applyLevelUps(tx, jid); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return c.Reply(fmt.Sprintf("%s\n+%d XP\n+%d coins\nEnergi tersisa: %d", label, xp, coins, newEnergy))
}
func applyLevelUps(tx *sql.Tx, jid string) error {
	var xp, level int
	if err := tx.QueryRow(`SELECT xp,level FROM profiles WHERE jid=?`, jid).Scan(&xp, &level); err != nil {
		return err
	}
	target := 1 + xp/100
	if target > level {
		_, err := tx.Exec(`UPDATE profiles SET level=? WHERE jid=?`, target, jid)
		return err
	}
	return nil
}
func maskJID(s string) string {
	if len(s) < 8 {
		return s
	}
	return s[:4] + "…" + s[len(s)-4:]
}
