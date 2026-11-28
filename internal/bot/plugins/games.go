package plugins

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"mountstore/internal/bot/commands"
	"mountstore/internal/bot/core"
	"strconv"
	"strings"
	"sync"
	"time"
)

type guessGame struct {
	answer, tries int
	started       time.Time
}
type quizGame struct {
	answer   int
	question string
	expires  time.Time
}

var gameState = struct {
	sync.Mutex
	guesses map[string]guessGame
	quizzes map[string]quizGame
}{guesses: map[string]guessGame{}, quizzes: map[string]quizGame{}}

func registerGames(a *core.App, r *commands.Registry) {
	register := func(name string, aliases []string, desc string, fn commands.Handler) {
		r.Register(commands.Command{Name: name, Aliases: aliases, Description: desc, Category: "Games", Handler: fn})
	}
	register("tebakangka", []string{"guess"}, "Tebak angka adaptif 1-100 dengan hint", func(c *commands.Context) error {
		key := gameKey(c)
		if len(c.Args) == 0 {
			return c.Reply("*TEBAK ANGKA*\n.tebakangka start [maks]\n.tebakangka 1-100")
		}
		if strings.EqualFold(c.Args[0], "start") {
			max := 100
			if len(c.Args) > 1 {
				v, e := strconv.Atoi(c.Args[1])
				if e != nil || v < 2 || v > 10000 {
					return c.Reply("Maksimum angka harus 2-10000.")
				}
				max = v
			}
			n, e := rand.Int(rand.Reader, big.NewInt(int64(max)))
			if e != nil {
				return e
			}
			gameState.Lock()
			gameState.guesses[key] = guessGame{answer: int(n.Int64()) + 1, started: time.Now()}
			gameState.Unlock()
			return c.Reply(fmt.Sprintf("Angka rahasia 1-%d sudah dipilih. Tebak sekarang!", max))
		}
		n, e := strconv.Atoi(c.Args[0])
		if e != nil || n < 1 {
			return c.Reply("Masukkan tebakan angka positif.")
		}
		gameState.Lock()
		g, ok := gameState.guesses[key]
		if ok {
			g.tries++
			gameState.guesses[key] = g
		}
		if ok && n == g.answer {
			delete(gameState.guesses, key)
		}
		gameState.Unlock()
		if !ok {
			return c.Reply("Belum ada game. Mulai dengan .tebakangka start [maks].")
		}
		if n == g.answer {
			return c.Reply(fmt.Sprintf("Tepat! Jawaban %d ditemukan dalam %d tebakan (%s).", n, g.tries, time.Since(g.started).Round(time.Second)))
		}
		hint := "Terlalu kecil "
		if n > g.answer {
			hint = "Terlalu besar "
		}
		return c.Reply(fmt.Sprintf("%s | Tebakan ke-%d", hint, g.tries))
	})
	register("mathquiz", []string{"kuismatematika"}, "Kuis matematika acak dengan timer 60 detik", func(c *commands.Context) error {
		key := gameKey(c)
		if len(c.Args) > 0 && strings.EqualFold(c.Args[0], "answer") {
			return answerMathQuiz(c, key)
		}
		x, _ := rand.Int(rand.Reader, big.NewInt(30))
		y, _ := rand.Int(rand.Reader, big.NewInt(30))
		op, _ := rand.Int(rand.Reader, big.NewInt(3))
		left, right := int(x.Int64())+1, int(y.Int64())+1
		symbol, ans := "+", left+right
		switch op.Int64() {
		case 1:
			symbol = "-"
			if right > left {
				left, right = right, left
			}
			ans = left - right
		case 2:
			symbol = "×"
			ans = left * right
		}
		gameState.Lock()
		gameState.quizzes[key] = quizGame{answer: ans, question: fmt.Sprintf("%d %s %d", left, symbol, right), expires: time.Now().Add(time.Minute)}
		gameState.Unlock()
		return c.Reply(fmt.Sprintf("*MATH QUIZ*\n%s = ?\nJawab: .mathquiz answer ANGKA\nWaktu: 60 detik", fmt.Sprintf("%d %s %d", left, symbol, right)))
	})
	register("suit", []string{"suitgame"}, "Batu gunting kertas melawan bot", func(c *commands.Context) error {
		if len(c.Args) != 1 {
			return c.Reply("Format: .suit batu|gunting|kertas")
		}
		user := strings.ToLower(c.Args[0])
		if user != "batu" && user != "gunting" && user != "kertas" {
			return c.Reply("Pilihan: batu, gunting, kertas.")
		}
		n, e := rand.Int(rand.Reader, big.NewInt(3))
		if e != nil {
			return e
		}
		choices := []string{"batu", "gunting", "kertas"}
		bot := choices[n.Int64()]
		result := "Seri "
		if user != bot {
			if (user == "batu" && bot == "gunting") || (user == "gunting" && bot == "kertas") || (user == "kertas" && bot == "batu") {
				result = "Kamu menang "
			} else {
				result = "Bot menang "
			}
		}
		return c.Reply(fmt.Sprintf("*SUIT*\nKamu: %s\nBot: %s\n%s", user, bot, result))
	})
	register("dicegame", []string{"rollgame"}, "Lempar dadu dan raih skor tertinggi", func(c *commands.Context) error {
		n, e := rand.Int(rand.Reader, big.NewInt(6))
		if e != nil {
			return e
		}
		return c.Reply(fmt.Sprintf("Dadu kamu: *%d*\n%s", n.Int64()+1, []string{"Coba lagi!", "Lumayan!", "Bagus!", "Hebat!", "Nyaris sempurna!", "JACKPOT! "}[n.Int64()]))
	})
	register("gamehelp", []string{"games"}, "Panduan semua permainan", func(c *commands.Context) error {
		return c.Reply("*GAME CENTER*\n• .tebakangka start [maks]\n• .mathquiz\n• .mathquiz answer ANGKA\n• .suit batu|gunting|kertas\n• .dicegame\n\nGame berjalan per chat dan pemain. Hindari spam agar permainan tetap adil.")
	})
}

func gameKey(c *commands.Context) string { return c.Chat.String() + ":" + c.Sender.String() }
func answerMathQuiz(c *commands.Context, key string) error {
	if len(c.Args) < 2 {
		return c.Reply("Format: .mathquiz answer ANGKA")
	}
	n, e := strconv.Atoi(c.Args[1])
	if e != nil {
		return c.Reply("Jawaban harus angka.")
	}
	gameState.Lock()
	q, ok := gameState.quizzes[key]
	if ok {
		delete(gameState.quizzes, key)
	}
	gameState.Unlock()
	if !ok {
		return c.Reply("Tidak ada kuis aktif. Ketik .mathquiz.")
	}
	if time.Now().After(q.expires) {
		return c.Reply("Waktu habis. Mulai kuis baru dengan .mathquiz.")
	}
	if n == q.answer {
		return c.Reply("Benar! Jawabannya " + strconv.Itoa(q.answer) + ".")
	}
	return c.Reply(fmt.Sprintf("Belum tepat. Jawaban: %d", q.answer))
}
