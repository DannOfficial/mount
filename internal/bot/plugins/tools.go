package plugins

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"html"
	"math"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

// registerTools adds deterministic, offline utility commands. All parsing is
// bounded and arithmetic is evaluated from Go's AST (never eval'd as code).
func registerTools(a *core.App, r *commands.Registry) {
	reg := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Tools", Handler: fn})
	}
	need := func(c *commands.Context) (string, error) {
		s := strings.TrimSpace(c.RawArgs)
		if s == "" {
			return "", c.Reply("Masukkan teks/argumen terlebih dahulu.")
		}
		return s, nil
	}
	reg("calc", []string{"calculate"}, "Kalkulator matematika aman (+ - * / % ^ dan kurung)", func(c *commands.Context) error {
		expr, err := need(c)
		if err != nil {
			return err
		}
		if len(expr) > 180 {
			return c.Reply("Ekspresi terlalu panjang (maks. 180 karakter).")
		}
		value, err := evalMath(expr)
		if err != nil {
			return c.Reply("Ekspresi tidak valid: " + err.Error())
		}
		return c.Reply(fmt.Sprintf("%s = %g", expr, value))
	})
	reg("base64", []string{"b64"}, "Encode teks ke Base64", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		return c.Reply(base64.StdEncoding.EncodeToString([]byte(s)))
	})
	reg("unbase64", []string{"deb64"}, "Decode Base64", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		b, e := base64.StdEncoding.DecodeString(s)
		if e != nil {
			return c.Reply("Base64 tidak valid.")
		}
		return c.Reply(string(b))
	})
	reg("urlencode", []string{"urlenc"}, "Encode URL component", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		return c.Reply(url.QueryEscape(s))
	})
	reg("urldecode", []string{"urldec"}, "Decode URL component", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		v, e := url.QueryUnescape(s)
		if e != nil {
			return c.Reply("Encoding URL tidak valid.")
		}
		return c.Reply(v)
	})
	reg("sha256", nil, "Hash SHA-256 teks", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		h := sha256.Sum256([]byte(s))
		return c.Reply(hex.EncodeToString(h[:]))
	})
	reg("sha1", nil, "Hash SHA-1 teks (bukan untuk password)", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		h := sha1.Sum([]byte(s))
		return c.Reply(hex.EncodeToString(h[:]))
	})
	reg("sha512", nil, "Hash SHA-512 teks", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		h := sha512.Sum512([]byte(s))
		return c.Reply(hex.EncodeToString(h[:]))
	})
	reg("json", []string{"jsonfmt", "beautify"}, "Rapikan JSON", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		var v any
		if e = json.Unmarshal([]byte(s), &v); e != nil {
			return c.Reply("JSON tidak valid: " + e.Error())
		}
		out, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		if len(out) > 6000 {
			return c.Reply("Hasil JSON terlalu panjang untuk satu pesan.")
		}
		return c.Reply("```json\n" + string(out) + "\n```")
	})
	reg("jsonmin", nil, "Minify JSON", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		var v any
		if e = json.Unmarshal([]byte(s), &v); e != nil {
			return c.Reply("JSON tidak valid.")
		}
		out, e := json.Marshal(v)
		if e != nil {
			return e
		}
		return c.Reply(string(out))
	})
	reg("uuid", nil, "Buat UUID v4", func(c *commands.Context) error {
		b := make([]byte, 16)
		if _, e := rand.Read(b); e != nil {
			return e
		}
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		s := hex.EncodeToString(b)
		return c.Reply(fmt.Sprintf("%s-%s-%s-%s-%s", s[:8], s[8:12], s[12:16], s[16:20], s[20:]))
	})
	reg("random", []string{"rand"}, "Angka acak: random MIN MAX", func(c *commands.Context) error {
		if len(c.Args) != 2 {
			return c.Reply("Format: " + a.Registry.DisplayPrefix() + "random 1 100")
		}
		lo, e1 := strconv.ParseInt(c.Args[0], 10, 64)
		hi, e2 := strconv.ParseInt(c.Args[1], 10, 64)
		if e1 != nil || e2 != nil || hi < lo || lo < -1_000_000_000_000 || hi > 1_000_000_000_000 || hi-lo > 1_000_000_000 {
			return c.Reply("Rentang angka tidak valid (maksimal 1 miliar).")
		}
		n, e := rand.Int(rand.Reader, bigIntRange(lo, hi))
		if e != nil {
			return e
		}
		return c.Reply(strconv.FormatInt(lo+n.Int64(), 10))
	})
	reg("choose", []string{"pick"}, "Pilih satu opsi acak dipisahkan |", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		opts := strings.Split(s, "|")
		clean := opts[:0]
		for _, v := range opts {
			if v = strings.TrimSpace(v); v != "" {
				clean = append(clean, v)
			}
		}
		if len(clean) < 2 {
			return c.Reply("Pisahkan minimal dua pilihan dengan tanda |.")
		}
		n, e := rand.Int(rand.Reader, bigIntRange(0, int64(len(clean)-1)))
		if e != nil {
			return e
		}
		return c.Reply("Pilihan: " + clean[n.Int64()])
	})
	reg("timestamp", []string{"nowunix"}, "Unix timestamp saat ini", func(c *commands.Context) error {
		return c.Reply(fmt.Sprintf("Unix: %d\nUTC: %s", time.Now().Unix(), time.Now().UTC().Format(time.RFC3339)))
	})
	reg("date", []string{"tanggal"}, "Tanggal dan waktu server", func(c *commands.Context) error {
		return c.Reply(a.Now().Format("Monday, 02 January 2006 15:04:05 MST"))
	})
	reg("unixdate", nil, "Konversi Unix timestamp ke tanggal", func(c *commands.Context) error {
		if len(c.Args) != 1 {
			return c.Reply("Format: " + a.Registry.DisplayPrefix() + "unixdate 1700000000")
		}
		n, e := strconv.ParseInt(c.Args[0], 10, 64)
		if e != nil {
			return c.Reply("Timestamp tidak valid.")
		}
		return c.Reply(time.Unix(n, 0).UTC().Format(time.RFC3339))
	})
	reg("bytes", []string{"filesize"}, "Konversi byte ke ukuran manusia", func(c *commands.Context) error {
		if len(c.Args) != 1 {
			return c.Reply("Format: " + a.Registry.DisplayPrefix() + "bytes 1048576")
		}
		n, e := strconv.ParseUint(c.Args[0], 10, 64)
		if e != nil {
			return c.Reply("Masukkan jumlah byte yang valid.")
		}
		return c.Reply(bytesHuman(n))
	})
	reg("password", []string{"genpass"}, "Buat password acak kriptografis (password [panjang])", func(c *commands.Context) error {
		n := 20
		if len(c.Args) > 0 {
			v, e := strconv.Atoi(c.Args[0])
			if e != nil || v < 8 || v > 64 {
				return c.Reply("Panjang password harus 8-64.")
			}
			n = v
		}
		const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%_-"
		out := make([]byte, n)
		for i := range out {
			x, e := rand.Int(rand.Reader, bigIntRange(0, int64(len(alphabet)-1)))
			if e != nil {
				return e
			}
			out[i] = alphabet[x.Int64()]
		}
		return c.Reply("Password acak:\n`" + string(out) + "`\nJangan bagikan password ini.")
	})
	reg("percent", nil, "Hitung persentase: percent NILAI TOTAL", func(c *commands.Context) error {
		if len(c.Args) != 2 {
			return c.Reply("Format: " + a.Registry.DisplayPrefix() + "percent 25 200")
		}
		x, e1 := strconv.ParseFloat(c.Args[0], 64)
		y, e2 := strconv.ParseFloat(c.Args[1], 64)
		if e1 != nil || e2 != nil || y == 0 {
			return c.Reply("Masukkan dua angka dan total tidak boleh nol.")
		}
		return c.Reply(fmt.Sprintf("%.4g%%", x/y*100))
	})
	reg("convert", []string{"unit"}, "Konversi suhu: convert C 25 atau convert F 77", func(c *commands.Context) error {
		if len(c.Args) != 2 {
			return c.Reply("Format: convert C 25 atau convert F 77")
		}
		n, e := strconv.ParseFloat(c.Args[1], 64)
		if e != nil {
			return c.Reply("Suhu tidak valid.")
		}
		switch strings.ToUpper(c.Args[0]) {
		case "C":
			return c.Reply(fmt.Sprintf("%.2f °C = %.2f °F", n, n*9/5+32))
		case "F":
			return c.Reply(fmt.Sprintf("%.2f °F = %.2f °C", n, (n-32)*5/9))
		default:
			return c.Reply("Gunakan C atau F.")
		}
	})
	reg("binary", nil, "Encode teks ke biner UTF-8", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		if len(s) > 500 {
			return c.Reply("Maksimal 500 byte.")
		}
		var b strings.Builder
		for i, v := range []byte(s) {
			if i > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(&b, "%08b", v)
		}
		return c.Reply(b.String())
	})
	reg("unbinary", nil, "Decode biner UTF-8 (byte dipisah spasi)", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		fields := strings.Fields(s)
		if len(fields) > 500 {
			return c.Reply("Input terlalu panjang.")
		}
		out := make([]byte, 0, len(fields))
		for _, f := range fields {
			if len(f) != 8 {
				return c.Reply("Setiap byte harus 8 bit.")
			}
			n, e := strconv.ParseUint(f, 2, 8)
			if e != nil {
				return c.Reply("Format biner tidak valid.")
			}
			out = append(out, byte(n))
		}
		return c.Reply(string(out))
	})
	reg("hex", nil, "Encode teks ke hexadecimal", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		return c.Reply(hex.EncodeToString([]byte(s)))
	})
	reg("unhex", nil, "Decode hexadecimal", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		b, e := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
		if e != nil {
			return c.Reply("Hex tidak valid.")
		}
		return c.Reply(string(b))
	})
	reg("md5", nil, "Hash MD5 untuk checksum non-keamanan", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		h := md5.Sum([]byte(s))
		return c.Reply(hex.EncodeToString(h[:]))
	})
	reg("sha384", nil, "Hash SHA-384 teks", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		h := sha512.Sum384([]byte(s))
		return c.Reply(hex.EncodeToString(h[:]))
	})
	reg("base32", nil, "Encode teks ke Base32", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		return c.Reply(base32.StdEncoding.EncodeToString([]byte(s)))
	})
	reg("unbase32", nil, "Decode Base32", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		b, e := base32.StdEncoding.DecodeString(strings.ToUpper(s))
		if e != nil {
			return c.Reply("Base32 tidak valid.")
		}
		return c.Reply(string(b))
	})
	reg("rot13", nil, "Transformasi ROT13", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		out := strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z':
				return 'a' + (r-'a'+13)%26
			case r >= 'A' && r <= 'Z':
				return 'A' + (r-'A'+13)%26
			}
			return r
		}, s)
		return c.Reply(out)
	})
	reg("htmlescape", nil, "Escape karakter HTML", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		return c.Reply(html.EscapeString(s))
	})
	reg("htmlunescape", nil, "Decode entity HTML", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		return c.Reply(html.UnescapeString(s))
	})
	reg("urlinfo", nil, "Parse komponen URL", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		u, e := url.ParseRequestURI(s)
		if e != nil || u.Host == "" {
			return c.Reply("URL tidak valid. Sertakan https://")
		}
		return c.Reply(fmt.Sprintf("Scheme: %s\nHost: %s\nPath: %s\nQuery: %s", u.Scheme, u.Host, u.Path, u.RawQuery))
	})
	reg("number", []string{"numformat"}, "Format angka dengan pemisah ribuan", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		n, e := strconv.ParseInt(strings.ReplaceAll(s, ".", ""), 10, 64)
		if e != nil {
			return c.Reply("Masukkan bilangan bulat.")
		}
		raw := strconv.FormatInt(n, 10)
		neg := ""
		if strings.HasPrefix(raw, "-") {
			neg = "-"
			raw = strings.TrimPrefix(raw, "-")
		}
		for i := len(raw) - 3; i > 0; i -= 3 {
			raw = raw[:i] + "." + raw[i:]
		}
		return c.Reply(neg + raw)
	})
	reg("average", []string{"avg"}, "Rata-rata angka dipisahkan spasi", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		f := strings.Fields(strings.ReplaceAll(s, ",", " "))
		if len(f) == 0 || len(f) > 200 {
			return c.Reply("Masukkan 1-200 angka.")
		}
		sum := 0.0
		for _, v := range f {
			x, e := strconv.ParseFloat(v, 64)
			if e != nil {
				return c.Reply("Angka tidak valid: " + v)
			}
			sum += x
		}
		return c.Reply(fmt.Sprintf("Rata-rata: %.6g", sum/float64(len(f))))
	})
	reg("sum", nil, "Jumlahkan daftar angka", func(c *commands.Context) error {
		s, e := need(c)
		if e != nil {
			return e
		}
		f := strings.Fields(strings.ReplaceAll(s, ",", " "))
		if len(f) == 0 || len(f) > 200 {
			return c.Reply("Masukkan 1-200 angka.")
		}
		sum := 0.0
		for _, v := range f {
			x, e := strconv.ParseFloat(v, 64)
			if e != nil {
				return c.Reply("Angka tidak valid: " + v)
			}
			sum += x
		}
		return c.Reply(fmt.Sprintf("Total: %.10g", sum))
	})
}

func bigIntRange(min, max int64) *big.Int { return big.NewInt(max - min + 1) }

func evalMath(source string) (float64, error) {
	expr, err := parser.ParseExpr(source)
	if err != nil {
		return 0, fmt.Errorf("syntax")
	}
	var walk func(ast.Expr) (float64, error)
	walk = func(e ast.Expr) (float64, error) {
		switch n := e.(type) {
		case *ast.BasicLit:
			if n.Kind != token.INT && n.Kind != token.FLOAT {
				return 0, fmt.Errorf("angka saja")
			}
			return strconv.ParseFloat(n.Value, 64)
		case *ast.ParenExpr:
			return walk(n.X)
		case *ast.UnaryExpr:
			v, e := walk(n.X)
			if e != nil {
				return 0, e
			}
			if n.Op == token.SUB {
				return -v, nil
			}
			if n.Op == token.ADD {
				return v, nil
			}
			return 0, fmt.Errorf("operator unary")
		case *ast.BinaryExpr:
			l, e := walk(n.X)
			if e != nil {
				return 0, e
			}
			rr, e := walk(n.Y)
			if e != nil {
				return 0, e
			}
			var v float64
			switch n.Op {
			case token.ADD:
				v = l + rr
			case token.SUB:
				v = l - rr
			case token.MUL:
				v = l * rr
			case token.QUO:
				if rr == 0 {
					return 0, fmt.Errorf("pembagian nol")
				}
				v = l / rr
			case token.REM:
				if rr == 0 {
					return 0, fmt.Errorf("modulo nol")
				}
				v = math.Mod(l, rr)
			case token.XOR:
				v = math.Pow(l, rr)
			default:
				return 0, fmt.Errorf("operator tidak didukung")
			}
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e100 {
				return 0, fmt.Errorf("hasil di luar batas")
			}
			return v, nil
		default:
			return 0, fmt.Errorf("ekspresi tidak didukung")
		}
	}
	return walk(expr)
}
