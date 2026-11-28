package plugins

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"

	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
)

func registerFun(a *core.App, r *commands.Registry) {
	reg := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Fun", Handler: fn})
	}
	reg("coinflip", []string{"coin"}, "Lempar koin", func(c *commands.Context) error {
		n, e := rand.Int(rand.Reader, big.NewInt(2))
		if e != nil {
			return e
		}
		if n.Int64() == 0 {
			return c.Reply("Hasil: HEAD")
		}
		return c.Reply("Hasil: TAIL")
	})
	reg("dice", []string{"dadu"}, "Lempar dadu 1-6", func(c *commands.Context) error {
		n, e := rand.Int(rand.Reader, big.NewInt(6))
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Kamu mendapatkan angka %d", n.Int64()+1))
	})
	reg("8ball", []string{"ask"}, "Jawab pertanyaan dengan magic 8-ball", func(c *commands.Context) error {
		if strings.TrimSpace(c.RawArgs) == "" {
			return c.Reply("Ajukan pertanyaan terlebih dahulu.")
		}
		answers := []string{"Sangat mungkin.", "Sepertinya iya.", "Tanda-tandanya baik.", "Coba lagi nanti.", "Belum bisa dipastikan.", "Jangan berharap dulu.", "Kemungkinan kecil.", "Tidak."}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(answers))))
		if e != nil {
			return e
		}
		return c.Reply("" + answers[n.Int64()])
	})
	reg("rate", []string{"nilai"}, "Beri rating acak untuk sesuatu", func(c *commands.Context) error {
		if strings.TrimSpace(c.RawArgs) == "" {
			return c.Reply("Format: rate sesuatu")
		}
		n, e := rand.Int(rand.Reader, big.NewInt(101))
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Rating untuk %s: %d/100", c.RawArgs, n.Int64()))
	})
	reg("ship", nil, "Hitung kecocokan dua nama: ship nama1|nama2", func(c *commands.Context) error {
		p := strings.SplitN(c.RawArgs, "|", 2)
		if len(p) != 2 || strings.TrimSpace(p[0]) == "" || strings.TrimSpace(p[1]) == "" {
			return c.Reply("Format: ship nama pertama|nama kedua")
		}
		h := uint64(0)
		for _, x := range strings.ToLower(strings.TrimSpace(p[0]) + "/" + strings.TrimSpace(p[1])) {
			h = (h*33 + uint64(x)) % 101
		}
		return c.Reply(fmt.Sprintf("%s + %s = %d%%", strings.TrimSpace(p[0]), strings.TrimSpace(p[1]), h))
	})
	reg("truth", nil, "Pertanyaan truth acak", func(c *commands.Context) error {
		q := []string{"Apa hal paling memalukan yang pernah kamu alami?", "Siapa orang terakhir yang kamu stalk di media sosial?", "Apa kebohongan kecil yang sering kamu ucapkan?", "Apa ketakutan yang belum pernah kamu ceritakan?", "Apa keputusan yang ingin kamu ubah?"}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("TRUTH\n" + q[n.Int64()])
	})
	reg("dare", nil, "Tantangan dare acak yang aman", func(c *commands.Context) error {
		q := []string{"Kirim satu pujian tulus kepada teman.", "Ceritakan pengalaman lucu dalam 30 detik.", "Gunakan emoji yang paling menggambarkan mood-mu.", "Sebutkan tiga hal yang kamu syukuri.", "Nyanyikan satu bait lagu favorit (tanpa merekam orang lain)."}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("DARE\n" + q[n.Int64()])
	})
	reg("compliment", nil, "Berikan pujian acak", func(c *commands.Context) error {
		q := []string{"Kamu punya cara berpikir yang menarik.", "Energi positifmu bisa menular.", "Kamu lebih hebat dari yang kamu kira.", "Ketekunanmu patut diapresiasi.", "Kehadiranmu berarti bagi orang lain."}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("" + q[n.Int64()])
	})
	reg("motivate", []string{"quote"}, "Kutipan motivasi singkat", func(c *commands.Context) error {
		q := []string{"Mulai kecil, tetapi mulai hari ini.", "Konsistensi mengalahkan motivasi yang datang sesekali.", "Kesalahan adalah data untuk langkah berikutnya.", "Istirahat juga bagian dari proses.", "Fokus pada progres, bukan kesempurnaan."}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("" + q[n.Int64()])
	})
	reg("joke", []string{"lawak"}, "Lelucon singkat", func(c *commands.Context) error {
		q := []string{"Kenapa programmer suka kopi? Karena butuh Java.", "Bug itu bukan serangga, tapi fitur yang belum disetujui.", "Kenapa komputer dingin? Karena banyak Windows.", "Ada 10 jenis orang: yang paham biner dan yang tidak."}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("" + q[n.Int64()])
	})
	reg("fortune", nil, "Pesan keberuntungan acak", func(c *commands.Context) error {
		q := []string{"Kesempatan baik datang dari persiapan.", "Hari ini cocok untuk menyelesaikan hal tertunda.", "Satu percakapan baik bisa mengubah harimu.", "Jangan buru-buru; langkah kecil tetap berarti.", "Kejutan menyenangkan mungkin datang dari hal sederhana."}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("" + q[n.Int64()])
	})
	reg("riddle", nil, "Teka-teki singkat", func(c *commands.Context) error {
		q := []string{`Apa yang punya banyak kunci tetapi tidak bisa membuka pintu?
Jawaban: Piano.`, `Apa yang semakin basah saat mengeringkan?
Jawaban: Handuk.`, `Apa yang punya leher tetapi tidak punya kepala?
Jawaban: Botol.`, `Apa yang selalu datang tetapi tidak pernah tiba?
Jawaban: Hari esok.`}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("" + q[n.Int64()])
	})
	reg("yesno", nil, "Jawaban ya/tidak acak", func(c *commands.Context) error {
		q := []string{"YA", "TIDAK", "MUNGKIN", "TANYA LAGI NANTI"}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply("" + q[n.Int64()])
	})
	reg("emojirandom", nil, "Pilih emoji acak", func(c *commands.Context) error {
		q := []string{"", "", "", "", "", "", "", "", "", "", "", ""}
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(q))))
		if e != nil {
			return e
		}
		return c.Reply(q[n.Int64()])
	})
	reg("clap", nil, "Tambahkan efek tepuk tangan di antara kata", func(c *commands.Context) error {
		if strings.TrimSpace(c.RawArgs) == "" {
			return c.Reply("Masukkan teks.")
		}
		return c.Reply("" + strings.Join(strings.Fields(c.RawArgs), " ") + " ")
	})
	reg("cheer", nil, "Kirim penyemangat singkat", func(c *commands.Context) error {
		return c.Reply("Kamu bisa! Ambil satu langkah kecil sekarang, lalu lanjutkan. Semangat!")
	})
	reg("goodnight", nil, "Ucapan selamat malam", func(c *commands.Context) error {
		return c.Reply("Selamat beristirahat. Semoga tidurmu nyenyak dan besok lebih baik.")
	})
	reg("goodmorning", nil, "Ucapan selamat pagi", func(c *commands.Context) error {
		return c.Reply("Selamat pagi! Semoga harimu produktif dan menyenangkan.")
	})
	reg("roses", nil, "Kirim ASCII art bunga", func(c *commands.Context) error {
		return c.Reply(`  @}-,-'--
  @}-,-'--
  @}-,-'--
Untukmu!`)
	})
	reg("coffee", nil, "Kirim ASCII art kopi", func(c *commands.Context) error {
		return c.Reply(` ( (
  ) )
........
|      |]
\      /
 ` + "`" + `----'
Coffee break!`)
	})
	reg("rps", []string{"suit"}, "Batu-gunting-kertas: rps batu|gunting|kertas", func(c *commands.Context) error {
		v := strings.ToLower(strings.TrimSpace(c.RawArgs))
		if v != "batu" && v != "gunting" && v != "kertas" {
			return c.Reply("Pilih: batu, gunting, atau kertas")
		}
		opts := []string{"batu", "gunting", "kertas"}
		n, e := rand.Int(rand.Reader, big.NewInt(3))
		if e != nil {
			return e
		}
		bot := opts[n.Int64()]
		res := "Seri!"
		if (v == "batu" && bot == "gunting") || (v == "gunting" && bot == "kertas") || (v == "kertas" && bot == "batu") {
			res = "Kamu menang!"
		} else if v != bot {
			res = "Bot menang!"
		}
		return c.Reply(fmt.Sprintf("Kamu: %s\nBot: %s\n%s", v, bot, res))
	})
}
