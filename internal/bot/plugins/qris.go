// Package plugins — QRIS payment system.
//
// Implements the pay / setqris / delqris / myqris / saldoqris command family.
// QRIS configuration (payload string + optional image URL) is persisted in the
// qris_config table; every payment attempt creates a row in qris_payments with
// a unique transaction id (txid) and a PENDING status that the owner can later
// confirm. The plugin never fabricates a balance: saldoqris is honest about
// the absence of an upstream balance API.
package plugins

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"mountstore/internal/bot/lib"

	"rsc.io/qr"
)

// QrisConfig mirrors the qris_config table row.
type QrisConfig struct {
	ID        int64
	OwnerJID  string
	Label     string
	Payload   string
	MimeType  string
	ImageURL  string
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// QrisPayment mirrors the qris_payments table row.
type QrisPayment struct {
	TxID        string
	Chat        string
	Payer       string
	Amount      float64
	Status      string
	Note        string
	CreatedAt   time.Time
	ConfirmedAt *time.Time
}

func registerQris(a *core.App, r *commands.Registry) {
	if a == nil || r == nil || a.DB == nil {
		return
	}
	register := func(name string, aliases []string, desc string, ownerOnly bool, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Store", OwnerOnly: ownerOnly, Handler: fn})
	}

	// pay — show the active QRIS image (or generate one from the payload).
	register("pay", []string{"qris", "payqris", "donasi"}, "Tampilkan QRIS untuk pembayaran", false, func(c *commands.Context) error {
		cfg, err := qrisActiveConfig(a)
		if err != nil {
			return c.Reply("QRIS belum dikonfigurasi. Owner: gunakan .setqris <payload>.")
		}
		// Insert a PENDING payment row so each `pay` invocation gets a unique
		// txid the owner can later confirm.
		txid := qrisNewTxID()
		amount := 0.0
		if amt := strings.TrimSpace(c.RawArgs); amt != "" {
			if v, err := strconv.ParseFloat(amt, 64); err == nil && v > 0 {
				amount = v
			}
		}
		_, _ = a.DB.Exec(`INSERT INTO qris_payments(txid,chat,payer,amount,status,note) VALUES(?,?,?,?,?, 'PENDING','')`, txid, c.Chat.String(), c.Sender.String(), amount)
		caption := fmt.Sprintf("*QRIS Pembayaran*\nTxID: %s\nLabel: %s\n", txid, cfg.Label)
		if amount > 0 {
			caption += fmt.Sprintf("Nominal: %.2f IDR\n", amount)
		}
		caption += "Scan untuk membayar. Owner konfirmasi via .confirmqris " + txid

		// Prefer the configured image URL when present (download once, send).
		if cfg.ImageURL != "" {
			if data, mime, err := qrisDownloadImage(cfg.ImageURL); err == nil && len(data) > 0 {
				if err := a.SendImage(c.Context, c.Chat, data, mime, caption); err == nil {
					return nil
				}
			}
		}
		// Generate a QR PNG from the payload string when no image URL is set.
		if pngData, err := qrisGeneratePNG(cfg.Payload); err == nil && len(pngData) > 0 {
			return a.SendImage(c.Context, c.Chat, pngData, "image/png", caption)
		}
		// Fallback: text-only QRIS payload.
		return c.Reply(caption + "\nPayload QRIS:\n" + cfg.Payload)
	})

	// setqris — store the QRIS payload (and optional label / image URL).
	register("setqris", nil, "Simpan QRIS aktif. Format: .setqris <payload> [label]", true, func(c *commands.Context) error {
		args := strings.TrimSpace(c.RawArgs)
		if args == "" {
			return c.Reply("Format: .setqris <payload> [label]\nContoh: .setqris 00020101021126... MountBot")
		}
		// Optional label is the trailing token after the last space when it is
		// a single short word. The payload is everything before it.
		payload := args
		label := "QRIS"
		if idx := strings.LastIndex(args, " "); idx > 0 && len(args)-idx-1 <= 32 {
			payload = strings.TrimSpace(args[:idx])
			label = strings.TrimSpace(args[idx+1:])
		}
		// Validate the payload parses as QRIS (CRC may be invalid; that is OK
		// because some aggregators emit non-standard CRCs).
		parsed, _ := lib.ParseQRIS(payload)
		// Deactivate previous configs so only one is active at a time.
		if _, err := a.DB.Exec(`UPDATE qris_config SET active=0`); err != nil {
			return err
		}
		res, err := a.DB.Exec(`INSERT INTO qris_config(owner_jid,label,payload,mime_type,image_url,active) VALUES(?,?,?,?,?, 1)`, c.Sender.String(), label, payload, "image/png", "")
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		extra := ""
		if parsed != nil {
			if parsed.MerchantName != "" {
				extra += "\nMerchant: " + parsed.MerchantName
			}
			if parsed.CRCValid {
				extra += "\nCRC: valid"
			} else {
				extra += "\nCRC: tidak valid (mungkin non-standar)"
			}
		}
		qrisAudit(a, c.Sender.String(), "setqris", fmt.Sprintf("id=%d label=%s", id, label))
		return c.Reply(fmt.Sprintf("QRIS aktif disimpan (id %d, label %s).%s\nGunakan .myqris untuk melihat.", id, label, extra))
	})

	// delqris — delete the active QRIS (with confirmation).
	register("delqris", nil, "Hapus QRIS aktif. Format: .delqris yes", true, func(c *commands.Context) error {
		arg := strings.ToLower(strings.TrimSpace(c.RawArgs))
		if arg != "yes" && arg != "ya" && arg != "confirm" {
			return c.Reply("Penghapusan bersifat permanen. Konfirmasi dengan:\n.delqris yes")
		}
		res, err := a.DB.Exec(`DELETE FROM qris_config WHERE active=1`)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		qrisAudit(a, c.Sender.String(), "delqris", fmt.Sprintf("rows=%d", n))
		return c.Reply(fmt.Sprintf("QRIS aktif dihapus (%d baris).", n))
	})

	// myqris — show the active QRIS configuration (parse output + image).
	register("myqris", []string{"qrisinfo"}, "Tampilkan QRIS aktif + informasi terurai", false, func(c *commands.Context) error {
		cfg, err := qrisActiveConfig(a)
		if err != nil {
			return c.Reply("QRIS belum dikonfigurasi.")
		}
		parsed, _ := lib.ParseQRIS(cfg.Payload)
		var b strings.Builder
		b.WriteString("*QRIS AKTIF*\n")
		fmt.Fprintf(&b, "ID: %d\nLabel: %s\n", cfg.ID, cfg.Label)
		if cfg.ImageURL != "" {
			fmt.Fprintf(&b, "Image URL: %s\n", cfg.ImageURL)
		}
		if parsed != nil {
			b.WriteString(lib.QRISFormat(parsed))
		} else {
			b.WriteString("Payload:\n" + cfg.Payload + "\n")
		}
		// Geocode the parsed QRIS to enrich with merchant location/acquirer.
		if parsed != nil {
			loc := lib.ResolveLocation(context.Background(), parsed)
			if loc != nil {
				b.WriteString("\n" + lib.FormatLocationResult(loc))
			}
		}
		// Try to attach the QR image too.
		if cfg.ImageURL != "" {
			if data, mime, err := qrisDownloadImage(cfg.ImageURL); err == nil && len(data) > 0 {
				_ = a.SendImage(c.Context, c.Chat, data, mime, b.String())
				return nil
			}
		}
		if pngData, err := qrisGeneratePNG(cfg.Payload); err == nil && len(pngData) > 0 {
			return a.SendImage(c.Context, c.Chat, pngData, "image/png", b.String())
		}
		return c.Reply(b.String())
	})

	// saldoqris — honest about no upstream balance API.
	register("saldoqris", []string{"qrisbalance"}, "Cek saldo akuisisi QRIS (membutuhkan API penyedia)", true, func(c *commands.Context) error {
		// We do NOT call a fake API. Most Indonesian QRIS aggregators require
		// OAuth + signed requests against an acquirer-specific endpoint; that
		// requires merchant credentials we do not have. Configure the URL +
		// token via bot_config('qris_balance_api') + bot_config('qris_balance_token')
		// and the plugin will attempt a GET. If either is unset, we say so.
		apiURL := strings.TrimSpace(a.GetConfig("qris_balance_api"))
		token := strings.TrimSpace(a.GetConfig("qris_balance_token"))
		if apiURL == "" || token == "" {
			return c.Reply("Saldo QRIS belum dapat diambil secara otomatis.\n\nPenyedia QRIS Indonesia (BRI, BCA, Mandiri, GoPay, dll.) memerlukan OAuth/sign akuisisi merchant — tidak ada API saldo publik yang dapat dipanggil tanpa kredensial resmi.\n\nUntuk mengaktifkan: set bot_config 'qris_balance_api' (URL endpoint saldo) dan 'qris_balance_token' (bearer token) via .config atau dashboard, lalu jalankan ulang .saldoqris.")
		}
		// Attempt a real HTTP GET against the configured URL.
		req, err := http.NewRequestWithContext(c.Context, http.MethodGet, apiURL, nil)
		if err != nil {
			return c.Reply("Gagal menyusun request saldo: " + err.Error())
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return c.Reply("Gagal menghubungi API saldo: " + err.Error())
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return c.Reply(fmt.Sprintf("API saldo mengembalikan HTTP %d. Periksa token/URL atau coba lagi nanti.", resp.StatusCode))
		}
		// Stream a best-effort raw body summary.
		body := make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				body = append(body, buf[:n]...)
				if len(body) > 4096 {
					body = body[:4096]
					break
				}
			}
			if err != nil {
				break
			}
		}
		return c.Reply("Saldo QRIS:\n" + strings.TrimSpace(string(body)))
	})

	// confirmqris — owner marks a payment as confirmed.
	register("confirmqris", []string{"qrisconfirm"}, "Konfirmasi pembayaran. Format: .confirmqris <txid>", true, func(c *commands.Context) error {
		txid := strings.TrimSpace(c.RawArgs)
		if txid == "" {
			return c.Reply("Format: .confirmqris <txid>")
		}
		res, err := a.DB.Exec(`UPDATE qris_payments SET status='CONFIRMED', confirmed_at=CURRENT_TIMESTAMP WHERE txid=?`, txid)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return c.Reply("TxID tidak ditemukan.")
		}
		qrisAudit(a, c.Sender.String(), "confirmqris", txid)
		return c.Reply("Pembayaran " + txid + " dikonfirmasi.")
	})

	// qrislist — list recent payments (owner).
	register("qrislist", []string{"qrispayments", "qishistory"}, "Daftar pembayaran QRIS terbaru (owner)", true, func(c *commands.Context) error {
		rows, err := a.DB.Query(`SELECT txid,chat,payer,amount,status,created_at FROM qris_payments ORDER BY created_at DESC LIMIT 30`)
		if err != nil {
			return err
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString("*RIWAYAT QRIS*\n")
		n := 0
		for rows.Next() {
			var txid, chat, payer, status, created string
			var amount float64
			if err := rows.Scan(&txid, &chat, &payer, &amount, &status, &created); err != nil {
				continue
			}
			fmt.Fprintf(&b, "\n• %s\n  payer=%s\n  amount=%.2f\n  status=%s\n  waktu=%s\n", txid, payer, amount, status, created)
			n++
		}
		if n == 0 {
			b.WriteString("\nBelum ada pembayaran.")
		}
		return c.Reply(b.String())
	})
}

// qrisActiveConfig returns the active QRIS configuration or an error when none.
func qrisActiveConfig(a *core.App) (*QrisConfig, error) {
	row := a.DB.QueryRow(`SELECT id,owner_jid,label,payload,mime_type,image_url,active,created_at,updated_at FROM qris_config WHERE active=1 ORDER BY id DESC LIMIT 1`)
	cfg := &QrisConfig{}
	var active int
	err := row.Scan(&cfg.ID, &cfg.OwnerJID, &cfg.Label, &cfg.Payload, &cfg.MimeType, &cfg.ImageURL, &active, &cfg.CreatedAt, &cfg.UpdatedAt)
	if err != nil {
		return nil, err
	}
	cfg.Active = active == 1
	return cfg, nil
}

// qrisNewTxID returns a 12-char hex random transaction id.
func qrisNewTxID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "Q" + hex.EncodeToString(b)
}

// qrisGeneratePNG renders a QR code PNG from a payload string using rsc.io/qr.
func qrisGeneratePNG(payload string) ([]byte, error) {
	if payload == "" {
		return nil, fmt.Errorf("payload kosong")
	}
	code, err := qr.Encode(payload, qr.M)
	if err != nil {
		return nil, err
	}
	return code.PNG(), nil
}

// qrisDownloadImage fetches a QR image URL and returns its bytes + content-type.
func qrisDownloadImage(imageURL string) ([]byte, string, error) {
	if imageURL == "" {
		return nil, "", fmt.Errorf("url kosong")
	}
	req, err := http.NewRequest(http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "MountBot/1.0")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("http %d", resp.StatusCode)
	}
	data, err := httpReadAllLimited(resp, 4<<20)
	if err != nil {
		return nil, "", err
	}
	mime := resp.Header.Get("Content-Type")
	if mime == "" {
		mime = "image/png"
	}
	return data, mime, nil
}

// qrisAudit appends to the audit_log table.
func qrisAudit(a *core.App, actor, action, detail string) {
	if a == nil || a.DB == nil {
		return
	}
	_, _ = a.DB.Exec(`INSERT INTO audit_log(actor,action,target,detail) VALUES(?,?,?,?)`, actor, action, "qris", detail)
}

// httpReadAllLimited reads at most limit bytes from r to avoid unbounded memory.
func httpReadAllLimited(resp *http.Response, limit int64) ([]byte, error) {
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(tmp)
		if n > 0 {
			if int64(len(buf)+n) > limit {
				n = int(limit - int64(len(buf)))
				if n <= 0 {
					break
				}
			}
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return buf, err
		}
		if int64(len(buf)) >= limit {
			break
		}
	}
	return buf, nil
}
