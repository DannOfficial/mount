package plugins
import (
        "context"
        "encoding/base64"
        "encoding/json"
        "fmt"
        "github.com/polymorfa/hypermeow/types"
        "mountstore/internal/bot/commands"
        "mountstore/internal/bot/core"
        "os/exec"
        "runtime"
        "runtime/debug"
        "sort"
        "strings"
        "sync"
        "time"
)
const (
        ownerEvalTimeout = 15 * time.Second
        ownerEvalMaxCode = 8 * 1024
        ownerEvalMaxOut  = 12 * 1024
)
type cappedBuffer struct {
        mu        sync.Mutex
        buf       strings.Builder
        remaining int
        truncated bool
}
func newCappedBuffer(limit int) *cappedBuffer {
        return &cappedBuffer{remaining: limit}
}
func (b *cappedBuffer) Write(p []byte) (int, error) {
        b.mu.Lock()
        defer b.mu.Unlock()
        n := len(p)
        keep := n
        if keep > b.remaining {
                keep = b.remaining
        }
        if keep > 0 {
                _, _ = b.buf.Write(p[:keep])
                b.remaining -= keep
        }
        if keep < n {
                b.truncated = true
        }
        return n, nil
}
func (b *cappedBuffer) String() string {
        b.mu.Lock()
        defer b.mu.Unlock()
        out := b.buf.String()
        if b.truncated {
                out += "\n… output dipotong karena melewati batas ukuran."
        }
        return out
}
func registerOwner(a *core.App, r *commands.Registry) {
        if a == nil || r == nil {
                return
        }
        r.Register(commands.Command{
                Name: "self", Description: "Aktifkan mode self (hanya owner)", Category: "Owner", OwnerOnly: true,
                Handler: func(c *commands.Context) error {
                        if err := a.SetSelfMode(true); err != nil {
                                return err
                        }
                        return c.Reply("Mode self aktif. Hanya owner yang dapat menggunakan bot.")
                },
        })
        r.Register(commands.Command{
                Name: "public", Description: "Aktifkan mode public", Category: "Owner", OwnerOnly: true,
                Handler: func(c *commands.Context) error {
                        if err := a.SetSelfMode(false); err != nil {
                                return err
                        }
                        return c.Reply("Mode public aktif. Bot menerima perintah dari pengguna.")
                },
        })
        r.Register(commands.Command{
                Name:        "owner",
                Description: "Informasi owner bot",
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        owners := a.OwnerNumbers()
                        if len(owners) == 0 {
                                return c.Reply("Owner belum dikonfigurasi di BOT_OWNER_NUMBERS environment variable.")
                        }
                        sort.Strings(owners)
                        for _, number := range owners {
                                if err := a.SendContact(c.Context, c.Chat, "Owner "+a.Name, number); err != nil {
                                        return fmt.Errorf("kirim kartu kontak owner: %w", err)
                                }
                        }
                        return c.Reply(fmt.Sprintf("*KONTAK OWNER %s* \nKartu kontak owner telah dikirim.", a.Name))
                },
        })
        r.Register(commands.Command{
                Name:        "status",
                Description: "Status sistem bot",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        st := a.Stats()
                        var mem runtime.MemStats
                        runtime.ReadMemStats(&mem)
                        return c.Reply(fmt.Sprintf(
                                "*MOUNTBOT STATUS*\nName: %s\nConnected: %t\nUptime: %s\nMessages: %d\nCommands: %d\nButtons: %d\nCommand errors: %d\nEvents: %d\nGoroutines: %d\nHeap: %s\nSys: %s\nGC cycles: %d\nGo: %s (%s/%s)\nTime: %s",
                                a.Name, st.Connected, st.Uptime.Round(time.Second), st.Messages,
                                st.Commands, st.Buttons, st.CommandErrors, st.Events, st.Goroutines,
                                formatBytes(mem.HeapAlloc), formatBytes(mem.Sys), mem.NumGC,
                                runtime.Version(), runtime.GOOS, runtime.GOARCH,
                                time.Now().Format(time.RFC3339),
                        ))
                },
        })
        r.Register(commands.Command{
                Name:        "runtime",
                Description: "Detail runtime dan penggunaan memori",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        var m runtime.MemStats
                        runtime.ReadMemStats(&m)
                        return c.Reply(fmt.Sprintf(
                                "*RUNTIME*\nGo: %s\nOS/Arch: %s/%s\nCPU: %d\nGoroutines: %d\nHeap alloc: %s\nHeap sys: %s\nStack: %s\nTotal alloc: %s\nGC cycles: %d\nLast GC: %s",
                                runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(),
                                runtime.NumGoroutine(), formatBytes(m.HeapAlloc), formatBytes(m.HeapSys),
                                formatBytes(m.StackInuse), formatBytes(m.TotalAlloc), m.NumGC,
                                formatLastGC(m.LastGC),
                        ))
                },
        })
        r.Register(commands.Command{
                Name:        "gc",
                Description: "Owner: jalankan garbage collector",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        var before, after runtime.MemStats
                        runtime.ReadMemStats(&before)
                        runtime.GC()
                        debug.FreeOSMemory()
                        runtime.ReadMemStats(&after)
                        freed := uint64(0)
                        if before.HeapAlloc > after.HeapAlloc {
                                freed = before.HeapAlloc - after.HeapAlloc
                        }
                        return c.Reply(fmt.Sprintf("GC selesai. Heap sebelum: %s | sesudah: %s | berkurang: %s", formatBytes(before.HeapAlloc), formatBytes(after.HeapAlloc), formatBytes(freed)))
                },
        })
        r.Register(commands.Command{
                Name: "plugins", Description: "Daftar dan atur status plugin", Category: "Owner", OwnerOnly: true,
                Handler: func(c *commands.Context) error {
                        args := strings.Fields(strings.TrimSpace(c.RawArgs))
                        if len(args) == 2 {
                                if a.SetPluginEnabled == nil {
                                        return c.Reply("Plugin manager belum siap.")
                                }
                                enabled := strings.EqualFold(args[1], "on") || strings.EqualFold(args[1], "enable")
                                if !enabled && !strings.EqualFold(args[1], "off") && !strings.EqualFold(args[1], "disable") {
                                        return c.Reply("Format: " + r.DisplayPrefix() + "plugins <nama> on|off")
                                }
                                if err := a.SetPluginEnabled(args[0], enabled); err != nil {
                                        return c.Reply(err.Error())
                                }
                                return c.Reply(fmt.Sprintf("Plugin %s %s.", args[0], map[bool]string{true: "diaktifkan", false: "dinonaktifkan"}[enabled]))
                        }
                        if a.PluginStates == nil {
                                return c.Reply("Plugin manager belum siap.")
                        }
                        states := a.PluginStates()
                        names := make([]string, 0, len(states))
                        for name := range states {
                                names = append(names, name)
                        }
                        sort.Strings(names)
                        var b strings.Builder
                        b.WriteString("*PLUGIN STATUS*\n")
                        for _, name := range names {
                                status := "OFF"
                                if states[name] {
                                        status = "ON"
                                }
                                fmt.Fprintf(&b, "\n• %s: %s", name, status)
                        }
                        b.WriteString("\n\nFormat: " + r.DisplayPrefix() + "plugins <nama> on|off")
                        return c.Reply(b.String())
                },
        })
        r.Register(commands.Command{
                Name:        "reloadplugins",
                Aliases:     []string{"reloadplugin"},
                Description: "Owner: muat ulang semua plugin",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        if a.ReloadPlugins == nil {
                                return c.Reply("Plugin manager belum siap.")
                        }
                        if err := a.ReloadPlugins(); err != nil {
                                return fmt.Errorf("reload plugin: %w", err)
                        }
                        return c.Reply("Semua plugin berhasil dimuat ulang.")
                },
        })
        r.Register(commands.Command{
                Name:        "eval",
                Aliases:     []string{"js"},
                Description: "Owner: jalankan JavaScript melalui Node.js",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        if strings.TrimSpace(c.RawArgs) == "" {
                                return c.Reply("Format: " + r.DisplayPrefix() + "eval <kode JavaScript>")
                        }
                        out, err := runJavaScriptInContext(c.RawArgs, a, c.Chat)
                        return replyEvalResult(c, out, err)
                },
        })
        r.Register(commands.Command{
                Name:        "exec",
                Aliases:     []string{"shell", "sh"},
                Description: "Owner: jalankan perintah shell lokal",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        if strings.TrimSpace(c.RawArgs) == "" {
                                return c.Reply("Format: " + r.DisplayPrefix() + "exec <perintah shell>")
                        }
                        out, err := runShell(c.RawArgs)
                        return replyEvalResult(c, out, err)
                },
        })
        r.Register(commands.Command{
                Name:        "evalhelp",
                Description: "Bantuan eval dan shell owner",
                OwnerOnly:   true,
                Category:    "Owner",
                Handler: func(c *commands.Context) error {
                        return c.Reply("*OWNER EVAL / SHELL*\n$ perintah       shell (PowerShell di Windows)\n=> kode          JavaScript\n-> kode          JavaScript async\n~> kode          JavaScript async\n> kode           JavaScript tanpa prefix bot\n" + r.DisplayPrefix() + "eval kode JavaScript\n" + r.DisplayPrefix() + "exec perintah shell\n\n*KIRIM PESAN / MEDIA VIA EVAL*\n=> await app.SendMessage(chat, \"Halo!\")\n=> await app.SendText(chat, \"Teks biasa\")\n=> await app.SendImage(chat, base64, \"image/jpeg\", \"caption\")\n=> await app.SendVideo(chat, base64, \"video/mp4\", \"caption\")\n=> await app.SendAudio(chat, base64, \"audio/mpeg\")\n=> await app.SendDocument(chat, base64, \"application/pdf\", \"file.pdf\", \"\")\n=> await app.SendContact(chat, \"Nama\", \"6281234567890\")\n=> await app.SendPollTracked(chat, \"Pertanyaan?\", [\"Ya\",\"Tidak\"], 1, \"poll\")\n\n*TOMBOL INTERAKTIF VIA EVAL*\n=> await app.SendQuickReplies(chat, \"Pilih menu\", \"Footer\", [{id:\"tes_a\",text:\"A\"},{id:\"tes_b\",text:\"B\"}])\n=> await app.SendNativeFlow(chat, {body:\"Tes tombol\",footer:\"Footer\",buttons:[{name:\"quick_reply\",params:{display_text:\"Klik\",id:\"tes_klik\"}}]})\n=> await app.SendURLButton(chat, \"Kunjungi situs\", \"Buka\", \"https://example.com\")\n\n`app` dan `chat` tersedia otomatis saat eval dipanggil dari chat. Method app yang didukung: SendMessage, SendText, SendImage, SendVideo, SendAudio, SendDocument, SendContact, SendPollTracked, SendQuickReplies, SendNativeFlow, SendNativeFlowWithOptions, SendURLButton, SendCallButton, SendCopyButton. Argumen `chat` opsional (default chat aktif). Media dikirim sebagai base64. Hanya owner. JavaScript membutuhkan Node.js di PATH. Timeout 15 detik; output dibatasi.")
                },
        })
        a.OnRawMessage = func(chat types.JID, sender, message string) bool {
                if !a.IsOwner(sender) {
                        return false
                }
                mode, code, ok := parseOwnerRawEval(message)
                if !ok {
                        return false
                }
                if strings.TrimSpace(code) == "" {
                        _ = a.SendText(context.Background(), chat, "Kode/perintah kosong. Ketik "+r.DisplayPrefix()+"evalhelp untuk bantuan.")
                        return true
                }
                var out string
                var err error
                if mode == "shell" {
                        out, err = runShell(code)
                } else {
                        out, err = runJavaScriptInContext(code, a, chat)
                }
                messageOut := formatEvalOutput(out, err)
                _ = a.SendText(context.Background(), chat, messageOut)
                return true
        }
}
func parseOwnerRawEval(message string) (mode, code string, ok bool) {
        message = strings.TrimSpace(message)
        switch {
        case strings.HasPrefix(message, "=>"):
                return "js", strings.TrimSpace(strings.TrimPrefix(message, "=>")), true
        case strings.HasPrefix(message, "->"):
                return "js", strings.TrimSpace(strings.TrimPrefix(message, "->")), true
        case strings.HasPrefix(message, "~>"):
                return "js", strings.TrimSpace(strings.TrimPrefix(message, "~>")), true
        case strings.HasPrefix(message, ">"):
                return "js", strings.TrimSpace(strings.TrimPrefix(message, ">")), true
        case strings.HasPrefix(message, "$"):
                return "shell", strings.TrimSpace(strings.TrimPrefix(message, "$")), true
        default:
                return "", "", false
        }
}
type evalAction struct {
        Method string            `json:"method"`
        Args   []json.RawMessage `json:"args"`
}
const evalActionMarker = "__MOUNTBOT_EVAL_ACTIONS__="
func runJavaScript(source string) (string, error) {
        return runJavaScriptInContext(source, nil, types.JID{})
}
func runJavaScriptInContext(source string, app *core.App, currentChat types.JID) (string, error) {
        if strings.TrimSpace(source) == "" {
                return "", fmt.Errorf("kode JavaScript kosong")
        }
        if len(source) > ownerEvalMaxCode {
                return "", fmt.Errorf("kode terlalu panjang (maksimum %d byte)", ownerEvalMaxCode)
        }
        node, err := exec.LookPath("node")
        if err != nil {
                return "", fmt.Errorf("Node.js tidak ditemukan di PATH; install Node.js untuk fitur JavaScript")
        }
        const runner = `const util = require('node:util');
const src = process.argv[1] || '';
const defaultChat = process.argv[2] || '';
const actions = [];
const queue = (method, args) => {
  actions.push({method, args});
  return Promise.resolve({queued: true, method});
};
globalThis.chat = defaultChat;
globalThis.app = Object.freeze({
  SendMessage: (...args) => queue('SendMessage', args),
  SendText: (...args) => queue('SendText', args),
  SendImage: (...args) => queue('SendImage', args),
  SendVideo: (...args) => queue('SendVideo', args),
  SendAudio: (...args) => queue('SendAudio', args),
  SendDocument: (...args) => queue('SendDocument', args),
  SendContact: (...args) => queue('SendContact', args),
  SendPollTracked: (...args) => queue('SendPollTracked', args),
  SendQuickReplies: (...args) => queue('SendQuickReplies', args),
  SendNativeFlow: (...args) => queue('SendNativeFlow', args),
  SendNativeFlowWithOptions: (...args) => queue('SendNativeFlowWithOptions', args),
  SendURLButton: (...args) => queue('SendURLButton', args),
  SendCallButton: (...args) => queue('SendCallButton', args),
  SendCopyButton: (...args) => queue('SendCopyButton', args)
});
const AsyncFunction = Object.getPrototypeOf(async function(){}).constructor;
(async () => {
  const params = ['require','process','console','Buffer','__filename','__dirname'];
  let fn;
  try { fn = new AsyncFunction(...params, 'return (' + src + '\n);'); }
  catch (_) { fn = new AsyncFunction(...params, src); }
  const result = await fn(require, process, console, Buffer, process.cwd(), process.cwd());
  if (result !== undefined) console.log(typeof result === 'string' ? result : util.inspect(result, {depth: 5, colors: false}));
  console.log('` + evalActionMarker + `' + JSON.stringify(actions));
})().catch(err => { console.error(err && err.stack ? err.stack : err); process.exitCode = 1; });`
        ctx, cancel := context.WithTimeout(context.Background(), ownerEvalTimeout)
        defer cancel()
        buf := newCappedBuffer(ownerEvalMaxOut)
        cmd := exec.CommandContext(ctx, node, "-e", runner, source, currentChat.String())
        cmd.Stdout, cmd.Stderr = buf, buf
        err = cmd.Run()
        if ctx.Err() == context.DeadlineExceeded {
                err = fmt.Errorf("eksekusi JavaScript melewati timeout %s", ownerEvalTimeout)
        }
        output := buf.String()
        output, actions, parseErr := extractEvalActions(output)
        if parseErr != nil && err == nil {
                err = parseErr
        }
        if len(actions) > 0 {
                if app == nil {
                        return strings.TrimSpace(output), fmt.Errorf("app bridge tidak tersedia; jalankan eval dari pesan WhatsApp")
                }
                for i, action := range actions {
                        if actionErr := dispatchEvalAction(ctx, app, currentChat, action); actionErr != nil {
                                return strings.TrimSpace(output), fmt.Errorf("app.%s (aksi %d): %w", action.Method, i+1, actionErr)
                        }
                }
        }
        return strings.TrimSpace(output), err
}
func extractEvalActions(output string) (string, []evalAction, error) {
        idx := strings.LastIndex(output, evalActionMarker)
        if idx < 0 {
                return output, nil, nil
        }
        line := strings.TrimSpace(output[idx+len(evalActionMarker):])
        if end := strings.IndexByte(line, '\n'); end >= 0 {
                line = strings.TrimSpace(line[:end])
        }
        var actions []evalAction
        if err := json.Unmarshal([]byte(line), &actions); err != nil {
                return strings.TrimSpace(output[:idx]), nil, fmt.Errorf("gagal membaca app bridge: %w", err)
        }
        return strings.TrimSpace(output[:idx]), actions, nil
}
func evalArgString(args []json.RawMessage, index int, fallback string) (string, error) {
        if index >= len(args) || string(args[index]) == "null" {
                return fallback, nil
        }
        var value string
        if err := json.Unmarshal(args[index], &value); err != nil {
                return "", fmt.Errorf("argumen %d harus berupa string", index+1)
        }
        return value, nil
}
func evalArgBytes(args []json.RawMessage, index int) ([]byte, error) {
        if index >= len(args) || string(args[index]) == "null" {
                return nil, fmt.Errorf("argumen %d wajib diisi (base64)", index+1)
        }
        var value string
        if err := json.Unmarshal(args[index], &value); err != nil {
                return nil, fmt.Errorf("argumen %d harus berupa string base64", index+1)
        }
        value = strings.TrimSpace(value)
        if value == "" {
                return nil, fmt.Errorf("argumen %d base64 kosong", index+1)
        }
        if data, err := base64.StdEncoding.DecodeString(value); err == nil {
                return data, nil
        }
        if data, err := base64.URLEncoding.DecodeString(value); err == nil {
                return data, nil
        }
        return nil, fmt.Errorf("argumen %d bukan base64 yang valid", index+1)
}
func evalTargetChat(args []json.RawMessage, current types.JID) (types.JID, int, error) {
        if len(args) == 0 {
                if current.User == "" && current.Server == "" {
                        return types.JID{}, 0, fmt.Errorf("chat tidak tersedia; gunakan app.method(chat, ...)")
                }
                return current, 0, nil
        }
        var raw string
        if err := json.Unmarshal(args[0], &raw); err != nil {
                return types.JID{}, 0, fmt.Errorf("argumen chat harus string")
        }
        if strings.TrimSpace(raw) == "" {
                return current, 1, nil
        }
        jid, err := types.ParseJID(raw)
        if err != nil {
                return types.JID{}, 0, fmt.Errorf("JID chat tidak valid: %w", err)
        }
        return jid, 1, nil
}
func dispatchEvalAction(ctx context.Context, app *core.App, current types.JID, action evalAction) error {
        jid, offset, err := evalTargetChat(action.Args, current)
        if err != nil {
                return err
        }
        args := action.Args[offset:]
        str := func(i int, fallback string) (string, error) { return evalArgString(args, i, fallback) }
        switch action.Method {
        case "SendQuickReplies":
                body, e := str(0, "")
                if e != nil {
                        return e
                }
                footer, e := str(1, "")
                if e != nil {
                        return e
                }
                if len(args) < 3 {
                        return fmt.Errorf("format: app.SendQuickReplies(chat, body, footer, [{id,text}])")
                }
                var rawChoices []map[string]any
                if e = json.Unmarshal(args[2], &rawChoices); e != nil {
                        return fmt.Errorf("choices harus array object")
                }
                choices := make([]struct{ ID, Text string }, 0, len(rawChoices))
                for _, item := range rawChoices {
                        id, _ := item["id"].(string)
                        text, _ := item["text"].(string)
                        if text == "" {
                                text, _ = item["display_text"].(string)
                        }
                        choices = append(choices, struct{ ID, Text string }{ID: id, Text: text})
                }
                return app.SendQuickReplies(ctx, jid, body, footer, choices...)
        case "SendNativeFlow":
                if len(args) < 1 {
                        return fmt.Errorf("format: app.SendNativeFlow(chat, {body,footer,title,buttons})")
                }
                var raw map[string]json.RawMessage
                if e := json.Unmarshal(args[0], &raw); e != nil {
                        return fmt.Errorf("options harus object")
                }
                var opts core.InteractiveMessageOptions
                _ = json.Unmarshal(raw["body"], &opts.Body)
                _ = json.Unmarshal(raw["footer"], &opts.Footer)
                _ = json.Unmarshal(raw["title"], &opts.Title)
                _ = json.Unmarshal(raw["buttonText"], &opts.ButtonText)
                if len(raw["buttons"]) == 0 {
                        return fmt.Errorf("options.buttons wajib diisi")
                }
                if e := json.Unmarshal(raw["buttons"], &opts.Buttons); e != nil {
                        return fmt.Errorf("buttons tidak valid: %w", e)
                }
                return app.SendNativeFlow(ctx, jid, opts)
        case "SendNativeFlowWithOptions":
                if len(args) < 3 {
                        return fmt.Errorf("format: app.SendNativeFlowWithOptions(chat, body, buttons, {title,buttonText})")
                }
                body, e := str(0, "")
                if e != nil {
                        return e
                }
                var buttons []core.NativeFlowButton
                if e = json.Unmarshal(args[1], &buttons); e != nil {
                        return fmt.Errorf("buttons tidak valid: %w", e)
                }
                var options core.NativeFlowOptions
                if e = json.Unmarshal(args[2], &options); e != nil {
                        return fmt.Errorf("options tidak valid: %w", e)
                }
                return app.SendNativeFlowWithOptions(ctx, jid, body, buttons, options)
        case "SendMessage", "SendText":
                text, e := str(0, "")
                if e != nil {
                        return e
                }
                if text == "" {
                        return fmt.Errorf("format: app.%s(chat, text) — text wajib diisi", action.Method)
                }
                return app.SendMessage(ctx, jid, text)
        case "SendImage":
                data, e := evalArgBytes(args, 0)
                if e != nil {
                        return e
                }
                mime, e := str(1, "image/jpeg")
                if e != nil {
                        return e
                }
                caption, e := str(2, "")
                if e != nil {
                        return e
                }
                return app.SendImage(ctx, jid, data, mime, caption)
        case "SendVideo":
                data, e := evalArgBytes(args, 0)
                if e != nil {
                        return e
                }
                mime, e := str(1, "video/mp4")
                if e != nil {
                        return e
                }
                caption, e := str(2, "")
                if e != nil {
                        return e
                }
                return app.SendVideo(ctx, jid, data, mime, caption)
        case "SendAudio":
                data, e := evalArgBytes(args, 0)
                if e != nil {
                        return e
                }
                mime, e := str(1, "audio/mpeg")
                if e != nil {
                        return e
                }
                return app.SendAudio(ctx, jid, data, mime)
        case "SendDocument":
                data, e := evalArgBytes(args, 0)
                if e != nil {
                        return e
                }
                mime, e := str(1, "application/octet-stream")
                if e != nil {
                        return e
                }
                fileName, e := str(2, "document")
                if e != nil {
                        return e
                }
                caption, e := str(3, "")
                if e != nil {
                        return e
                }
                return app.SendDocument(ctx, jid, data, mime, fileName, caption)
        case "SendContact":
                displayName, e := str(0, "")
                if e != nil {
                        return e
                }
                phone, e := str(1, "")
                if e != nil {
                        return e
                }
                if displayName == "" || phone == "" {
                        return fmt.Errorf("format: app.SendContact(chat, displayName, phone)")
                }
                return app.SendContact(ctx, jid, displayName, phone)
        case "SendPollTracked":
                question, e := str(0, "")
                if e != nil {
                        return e
                }
                if question == "" {
                        return fmt.Errorf("format: app.SendPollTracked(chat, question, [options], maxSelections, commandName)")
                }
                var options []string
                if e = json.Unmarshal(args[1], &options); e != nil {
                        return fmt.Errorf("options harus array string: %w", e)
                }
                if len(options) < 2 {
                        return fmt.Errorf("poll minimal 2 opsi")
                }
                maxSel := 1
                if len(args) > 2 && string(args[2]) != "null" {
                        var n int
                        if e = json.Unmarshal(args[2], &n); e == nil && n > 0 {
                                maxSel = n
                        }
                }
                cmdName, e := str(3, "poll")
                if e != nil {
                        return e
                }
                return app.SendPollTracked(ctx, jid, question, options, maxSel, cmdName)
        case "SendURLButton", "SendCallButton", "SendCopyButton":
                if len(args) < 3 {
                        return fmt.Errorf("format: app.%s(chat, body, buttonText, value)", action.Method)
                }
                body, e := str(0, "")
                if e != nil {
                        return e
                }
                text, e := str(1, "")
                if e != nil {
                        return e
                }
                value, e := str(2, "")
                if e != nil {
                        return e
                }
                switch action.Method {
                case "SendURLButton":
                        return app.SendURLButton(ctx, jid, body, text, value)
                case "SendCallButton":
                        return app.SendCallButton(ctx, jid, body, text, value)
                default:
                        return app.SendCopyButton(ctx, jid, body, text, value)
                }
        default:
                return fmt.Errorf("method app.%s tidak didukung", action.Method)
        }
}
func runShell(source string) (string, error) {
        if strings.TrimSpace(source) == "" {
                return "", fmt.Errorf("perintah shell kosong")
        }
        if len(source) > ownerEvalMaxCode {
                return "", fmt.Errorf("perintah terlalu panjang (maksimum %d byte)", ownerEvalMaxCode)
        }
        ctx, cancel := context.WithTimeout(context.Background(), ownerEvalTimeout)
        defer cancel()
        var cmd *exec.Cmd
        if runtime.GOOS == "windows" {
                ps, err := exec.LookPath("powershell.exe")
                if err != nil {
                        ps, err = exec.LookPath("pwsh.exe")
                }
                if err != nil {
                        return "", fmt.Errorf("PowerShell tidak ditemukan")
                }
                cmd = exec.CommandContext(ctx, ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", source)
        } else {
                sh, err := exec.LookPath("sh")
                if err != nil {
                        return "", fmt.Errorf("shell sh tidak ditemukan")
                }
                cmd = exec.CommandContext(ctx, sh, "-lc", source)
        }
        buf := newCappedBuffer(ownerEvalMaxOut)
        cmd.Stdout, cmd.Stderr = buf, buf
        err := cmd.Run()
        if ctx.Err() == context.DeadlineExceeded {
                err = fmt.Errorf("perintah shell melewati timeout %s", ownerEvalTimeout)
        }
        return strings.TrimSpace(buf.String()), err
}
func replyEvalResult(c *commands.Context, output string, err error) error {
        return c.Reply(formatEvalOutput(output, err))
}
func formatEvalOutput(output string, err error) string {
        output = strings.TrimSpace(output)
        if output == "" {
                output = "(tidak ada output)"
        }
        if err != nil {
                return "*Eval gagal*\n" + err.Error() + "\n\n" + output
        }
        return "*Eval berhasil*\n" + output
}
func formatBytes(n uint64) string {
        const unit = 1024
        if n < unit {
                return fmt.Sprintf("%d B", n)
        }
        div, exp := uint64(unit), 0
        for v := n / unit; v >= unit; v /= unit {
                div *= unit
                exp++
        }
        return fmt.Sprintf("%.2f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
func formatLastGC(ns uint64) string {
        if ns == 0 {
                return "belum pernah"
        }
        return time.Unix(0, int64(ns)).Format(time.RFC3339)
}
