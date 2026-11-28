package plugins

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"mountstore/internal/bot/lib"
)

func registerText(a *core.App, r *commands.Registry) {
	reg := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Text Tools", Handler: fn})
	}
	get := func(c *commands.Context) (string, error) {
		if strings.TrimSpace(c.RawArgs) == "" {
			return "", c.Reply("Masukkan teks terlebih dahulu.")
		}
		return c.RawArgs, nil
	}
	reg("translate", []string{"tr"}, "Terjemahkan teks: translate <kode-bahasa> <teks>", func(c *commands.Context) error {
		parts := strings.Fields(c.RawArgs)
		if len(parts) < 2 {
			return c.Reply("Format: translate <kode-bahasa-tujuan> <teks>\nContoh: translate en Selamat pagi")
		}
		ctx := c.Context
		if ctx == nil {
			ctx = context.Background()
		}
		result, err := lib.Translate(ctx, strings.TrimSpace(strings.TrimPrefix(c.RawArgs, parts[0])), "auto", parts[0])
		if err != nil {
			return c.Reply("Terjemahan gagal: " + err.Error())
		}
		return c.Reply("*TRANSLATE " + strings.ToUpper(parts[0]) + "*\n" + result)
	})
	reg("upper", []string{"uppercase"}, "Ubah teks menjadi huruf besar", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.ToUpper(s))
	})
	reg("lower", []string{"lowercase"}, "Ubah teks menjadi huruf kecil", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.ToLower(s))
	})
	reg("title", []string{"capitalize"}, "Kapitalisasi awal kata", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.Title(strings.ToLower(s)))
	})
	reg("reverse", []string{" balik"}, "Balik urutan karakter Unicode", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		rr := []rune(s)
		for i, j := 0, len(rr)-1; i < j; i, j = i+1, j-1 {
			rr[i], rr[j] = rr[j], rr[i]
		}
		return c.Reply(string(rr))
	})
	reg("trim", nil, "Hapus spasi di awal dan akhir", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.TrimSpace(s))
	})
	reg("length", []string{"charcount", "countchar"}, "Hitung karakter, byte, dan kata", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Karakter: %d\nByte: %d\nKata: %d\nBaris: %d", utf8.RuneCountInString(s), len(s), len(strings.Fields(s)), strings.Count(s, "\n")+1))
	})
	reg("wordcount", []string{"countword"}, "Hitung jumlah kata", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Jumlah kata: %d", len(strings.Fields(s))))
	})
	reg("linecount", nil, "Hitung jumlah baris", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Jumlah baris: %d", strings.Count(s, "\n")+1))
	})
	reg("words", []string{"sortwords"}, "Urutkan kata A-Z", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		w := strings.Fields(s)
		if len(w) > 300 {
			return c.Reply("Maksimal 300 kata.")
		}
		sortStringsFold(w)
		return c.Reply(strings.Join(w, " "))
	})
	reg("dedupe", []string{"unique"}, "Hilangkan kata duplikat", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		seen := map[string]bool{}
		out := []string{}
		for _, w := range strings.Fields(s) {
			k := strings.ToLower(w)
			if !seen[k] {
				seen[k] = true
				out = append(out, w)
			}
		}
		return c.Reply(strings.Join(out, " "))
	})
	reg("repeat", nil, "Ulangi teks: repeat JUMLAH|TEKS", func(c *commands.Context) error {
		p := strings.SplitN(c.RawArgs, "|", 2)
		if len(p) != 2 {
			return c.Reply("Format: repeat 3|Halo")
		}
		n, e := strconv.Atoi(strings.TrimSpace(p[0]))
		if e != nil || n < 1 || n > 20 {
			return c.Reply("Jumlah harus 1-20.")
		}
		s := strings.TrimSpace(p[1])
		if len(s)*n > 5000 {
			return c.Reply("Hasil terlalu panjang.")
		}
		return c.Reply(strings.Repeat(s+"\n", n))
	})
	reg("replace", nil, "Ganti teks: replace CARI|GANTI|TEKS", func(c *commands.Context) error {
		p := strings.SplitN(c.RawArgs, "|", 3)
		if len(p) != 3 || p[0] == "" {
			return c.Reply("Format: replace cari|ganti|teks")
		}
		if len(p[2]) > 5000 {
			return c.Reply("Teks terlalu panjang.")
		}
		return c.Reply(strings.ReplaceAll(p[2], p[0], p[1]))
	})
	reg("cleantext", []string{"sanitize"}, "Hilangkan karakter kontrol yang tidak perlu", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		s = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return -1
			}
			return r
		}, s)
		return c.Reply(s)
	})
	reg("noemoji", nil, "Hilangkan karakter emoji/simbol non-ASCII", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		s = strings.Map(func(r rune) rune {
			if r > unicode.MaxASCII {
				return -1
			}
			return r
		}, s)
		return c.Reply(s)
	})
	reg("alternating", []string{"mock"}, "Ubah huruf menjadi pola aLtErNaTiNg", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		upper := false
		out := []rune(s)
		for i, r := range out {
			if unicode.IsLetter(r) {
				if upper {
					out[i] = unicode.ToUpper(r)
				} else {
					out[i] = unicode.ToLower(r)
				}
				upper = !upper
			}
		}
		return c.Reply(string(out))
	})
	reg("bold", nil, "Format teks WhatsApp bold", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply("*" + s + "*")
	})
	reg("italic", nil, "Format teks WhatsApp italic", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply("_" + s + "_")
	})
	reg("strike", []string{"strikethrough"}, "Format teks WhatsApp strikethrough", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply("~" + s + "~")
	})
	reg("mono", []string{"code"}, "Format teks monospace", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply("`" + s + "`")
	})
	reg("blockquote", []string{"quote"}, "Format teks kutipan", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		lines := strings.Split(s, "\n")
		for i := range lines {
			lines[i] = "> " + lines[i]
		}
		return c.Reply(strings.Join(lines, "\n"))
	})
	reg("slug", nil, "Ubah teks menjadi slug URL sederhana", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		s = strings.ToLower(strings.TrimSpace(s))
		re := regexp.MustCompile(`[^a-z0-9]+`)
		s = re.ReplaceAllString(s, "-")
		s = strings.Trim(s, "-")
		return c.Reply(s)
	})
	reg("initials", nil, "Ambil inisial dari nama/kalimat", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		var b strings.Builder
		for _, w := range strings.Fields(s) {
			rr := []rune(w)
			if len(rr) > 0 {
				b.WriteRune(unicode.ToUpper(rr[0]))
			}
		}
		return c.Reply(b.String())
	})
	reg("linesort", nil, "Urutkan baris A-Z", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		lines := strings.Split(s, "\n")
		if len(lines) > 200 {
			return c.Reply("Maksimal 200 baris.")
		}
		sortStringsFold(lines)
		return c.Reply(strings.Join(lines, "\n"))
	})
	reg("stripspaces", nil, "Hapus seluruh spasi dan tab", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, s))
	})
	reg("singleline", nil, "Gabungkan teks menjadi satu baris", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.Join(strings.Fields(s), " "))
	})
	reg("removeempty", nil, "Hapus baris kosong", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		out := []string{}
		for _, v := range strings.Split(s, "\n") {
			if strings.TrimSpace(v) != "" {
				out = append(out, v)
			}
		}
		return c.Reply(strings.Join(out, "\n"))
	})
	reg("uniquelines", nil, "Hapus baris duplikat", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		seen := map[string]bool{}
		out := []string{}
		for _, v := range strings.Split(s, "\n") {
			k := strings.TrimSpace(v)
			if k != "" && !seen[k] {
				seen[k] = true
				out = append(out, v)
			}
		}
		return c.Reply(strings.Join(out, "\n"))
	})
	reg("snake", nil, "Ubah teks menjadi snake_case", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(toSeparatedWords(s, "_"))
	})
	reg("kebab", nil, "Ubah teks menjadi kebab-case", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(toSeparatedWords(s, "-"))
	})
	reg("camel", nil, "Ubah teks menjadi camelCase", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		w := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		for i := range w {
			w[i] = strings.ToLower(w[i])
			if i > 0 && len(w[i]) > 0 {
				rr := []rune(w[i])
				rr[0] = unicode.ToUpper(rr[0])
				w[i] = string(rr)
			}
		}
		return c.Reply(strings.Join(w, ""))
	})
	reg("wordfreq", nil, "Hitung frekuensi kata", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		freq := map[string]int{}
		for _, w := range strings.Fields(s) {
			freq[strings.ToLower(w)]++
		}
		if len(freq) > 100 {
			return c.Reply("Maksimal 100 kata unik.")
		}
		keys := make([]string, 0, len(freq))
		for k := range freq {
			keys = append(keys, k)
		}
		sortStringsFold(keys)
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, "%s: %d\n", k, freq[k])
		}
		return c.Reply(b.String())
	})
	reg("mask", nil, "Samarkan teks kecuali beberapa karakter akhir", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		parts := strings.SplitN(s, "|", 2)
		if len(parts) != 2 {
			return c.Reply("Format: mask teks|jumlah-karakter-terakhir")
		}
		n, e := strconv.Atoi(strings.TrimSpace(parts[1]))
		if e != nil || n < 0 || n > 20 {
			return c.Reply("Jumlah karakter harus 0-20.")
		}
		rr := []rune(parts[0])
		if n > len(rr) {
			n = len(rr)
		}
		for i := 0; i < len(rr)-n; i++ {
			if !unicode.IsSpace(rr[i]) {
				rr[i] = '•'
			}
		}
		return c.Reply(string(rr))
	})
	reg("initialcase", nil, "Kapitalisasi huruf pertama kalimat", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		out := []rune(strings.ToLower(s))
		capNext := true
		for i, r := range out {
			if capNext && unicode.IsLetter(r) {
				out[i] = unicode.ToUpper(r)
				capNext = false
			}
			if r == '.' || r == '!' || r == '?' || r == '\n' {
				capNext = true
			}
		}
		return c.Reply(string(out))
	})
	reg("removevowels", nil, "Hapus huruf vokal", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(strings.Map(func(r rune) rune {
			if strings.ContainsRune("aeiouAEIOU", r) {
				return -1
			}
			return r
		}, s))
	})
	reg("morse", nil, "Encode teks ASCII ke kode Morse", func(c *commands.Context) error {
		s, e := get(c)
		if e != nil {
			return e
		}
		return c.Reply(encodeMorse(s))
	})
	reg("rot13text", []string{"rot13str"}, "Alias transformasi ROT13", func(c *commands.Context) error {
		s, e := get(c)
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
}

func sortStringsFold(v []string) {
	// Insertion sort avoids another dependency and is adequate for bounded input.
	for i := 1; i < len(v); i++ {
		x := v[i]
		j := i - 1
		for j >= 0 && strings.ToLower(v[j]) > strings.ToLower(x) {
			v[j+1] = v[j]
			j--
		}
		v[j+1] = x
	}
}

func toSeparatedWords(s, sep string) string {
	var b strings.Builder
	rr := []rune(strings.TrimSpace(s))
	for i, r := range rr {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if i > 0 && (unicode.IsUpper(r) && (unicode.IsLower(rr[i-1]) || unicode.IsDigit(rr[i-1]))) {
				b.WriteString(sep)
			}
			b.WriteRune(unicode.ToLower(r))
		} else if b.Len() > 0 {
			cur := b.String()
			if !strings.HasSuffix(cur, sep) {
				b.WriteString(sep)
			}
		}
	}
	return strings.Trim(b.String(), sep)
}

func encodeMorse(s string) string {
	codes := map[rune]string{'a': ".-", 'b': "-...", 'c': "-.-.", 'd': "-..", 'e': ".", 'f': "..-.", 'g': "--.", 'h': "....", 'i': "..", 'j': ".---", 'k': "-.-", 'l': ".-..", 'm': "--", 'n': "-.", 'o': "---", 'p': ".--.", 'q': "--.-", 'r': ".-.", 's': "...", 't': "-", 'u': "..-", 'v': "...-", 'w': ".--", 'x': "-..-", 'y': "-.--", 'z': "--..", '0': "-----", '1': ".----", '2': "..---", '3': "...--", '4': "....-", '5': ".....", '6': "-....", '7': "--...", '8': "---..", '9': "----."}
	words := strings.Fields(strings.ToLower(s))
	out := make([]string, 0, len(words))
	for _, w := range words {
		letters := []string{}
		for _, r := range w {
			if code, ok := codes[r]; ok {
				letters = append(letters, code)
			}
		}
		out = append(out, strings.Join(letters, " "))
	}
	return strings.Join(out, " / ")
}
