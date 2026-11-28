package commands

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

type Context struct {
	Context                   context.Context
	Chat                      types.JID
	Sender                    types.JID
	SenderID                  string
	IsGroup, IsOwner, IsAdmin bool
	IsVIP, IsPremium          bool
	IsEnterprise              bool
	Prefix                    string // literal prefix actually used by this incoming command
	QuotedMessage             *events.Message
	LimitRemaining            int
	ConsumeLimit              func(int) error
	Args                      []string
	RawArgs                   string
	Reply                     func(string) error
	ReplyMentions             func(string, []string) error
	// ReplyButtons sends a Native Flow interactive reply carrying the given
	// buttons. All buttons must share one action type (quick_reply / cta_url /
	// cta_copy / cta_call), max 3. Core wires this to App.SendReplyButtons.
	ReplyButtons func(body, footer string, buttons []ButtonSpec) error
}

// ButtonSpec is the commands-package button definition passed to ReplyButtons.
// Populate exactly one of ID (quick_reply), URL (cta_url), Copy (cta_copy) or
// Phone (cta_call) per button.
type ButtonSpec struct {
	Text  string
	ID    string // quick_reply
	URL   string // cta_url
	Copy  string // cta_copy
	Phone string // cta_call
}
type Handler func(*Context) error
type Command struct {
	Name                                                       string
	Aliases                                                    []string
	Description                                                string
	Category                                                   string
	OwnerOnly, AdminOnly, VIPOnly, PremiumOnly, EnterpriseOnly bool
	GroupOnly                                                  bool
	LimitCost                                                  int
	Handler                                                    Handler
}
type Registry struct {
	Prefix        string // configured prefix: literal or anchored regular expression
	prefixDisplay string
	lastUsedMu    sync.RWMutex
	lastUsed      string // literal prefix most recently matched on an incoming command
	pollMu        sync.RWMutex
	polls         map[string]*TrackedPoll // poll creation message ID -> tracked poll metadata
	mu            sync.RWMutex
	items         map[string]Command
}

// TrackedPoll records a poll the bot has seen created (either via a registered
// command through SendPollTracked, or observed in a chat via trackPollCreation).
// Options holds the option labels in creation order so incoming vote hashes can
// be mapped back to human-readable labels.
type TrackedPoll struct {
	Command   string    // lower-cased owning command name, "" for user-created polls
	Question  string    // poll question text (best-effort)
	Options   []string  // option labels in creation order
	CreatedAt time.Time // when the poll was first observed
}

func NewRegistry(prefix string) *Registry {
	if strings.TrimSpace(prefix) == "" {
		prefix = "."
	}
	return &Registry{Prefix: prefix, prefixDisplay: detectPrefixDisplay(prefix), polls: make(map[string]*TrackedPoll), items: make(map[string]Command)}
}
func (r *Registry) Register(c Command) {
	if r == nil || strings.TrimSpace(c.Name) == "" || c.Handler == nil {
		return
	}
	c.Name = strings.ToLower(strings.TrimSpace(c.Name))
	if strings.TrimSpace(c.Category) == "" {
		c.Category = CategoryForCommand(c.Name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[c.Name] = c
	for _, alias := range c.Aliases {
		alias = strings.ToLower(strings.TrimSpace(alias))
		if alias != "" {
			r.items[alias] = c
		}
	}
}
func (r *Registry) Get(name string) (Command, bool) {
	if r == nil {
		return Command{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.items[strings.ToLower(name)]
	return c, ok
}
func (r *Registry) List() []Command {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Command, 0, len(r.items))
	seen := make(map[string]bool)
	for _, c := range r.items {
		if !seen[c.Name] {
			seen[c.Name] = true
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Replace swaps the full command table atomically; used by plugin reload.
func (r *Registry) Replace(commands []Command) {
	if r == nil {
		return
	}
	next := make(map[string]Command)
	for _, c := range commands {
		if strings.TrimSpace(c.Name) == "" || c.Handler == nil {
			continue
		}
		c.Name = strings.ToLower(strings.TrimSpace(c.Name))
		if strings.TrimSpace(c.Category) == "" {
			c.Category = CategoryForCommand(c.Name)
		}
		next[c.Name] = c
		for _, a := range c.Aliases {
			a = strings.ToLower(strings.TrimSpace(a))
			if a != "" {
				next[a] = c
			}
		}
	}
	r.mu.Lock()
	r.items = next
	r.mu.Unlock()
}

// Remove deletes a command and all of its aliases from the active registry.
func (r *Registry) Remove(name string) bool {
	if r == nil {
		return false
	}
	name = strings.ToLower(strings.TrimSpace(name))
	r.mu.Lock()
	defer r.mu.Unlock()
	cmd, ok := r.items[name]
	if !ok {
		return false
	}
	for key, item := range r.items {
		if item.Name == cmd.Name {
			delete(r.items, key)
		}
	}
	return true
}

// UpdateMetadata changes only the display metadata of a registered command.
func (r *Registry) UpdateMetadata(name, description, category string) bool {
	if r == nil {
		return false
	}
	name = strings.ToLower(strings.TrimSpace(name))
	r.mu.Lock()
	defer r.mu.Unlock()
	cmd, ok := r.items[name]
	if !ok {
		return false
	}
	cmd.Description = strings.TrimSpace(description)
	if strings.TrimSpace(category) != "" {
		cmd.Category = strings.TrimSpace(category)
	}
	for key, item := range r.items {
		if item.Name == cmd.Name {
			r.items[key] = cmd
		}
	}
	return true
}

// CategoryForCommand keeps menu categorization consistent across all plugins.
func CategoryForCommand(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	switch name {
	case "menu", "help", "ping", "debug", "format", "time", "greeting", "translate", "prefix", "uptime", "about":
		return "Umum"
	case "calc", "base64", "unbase64", "urlencode", "urldecode", "sha1", "sha256", "sha512", "uuid", "random", "choose", "timestamp", "date", "unixdate", "bytes", "password", "percent", "convert", "binary", "unbinary", "hex", "unhex", "json", "jsonmin", "md5", "sha384", "base32", "unbase32", "rot13", "htmlescape", "htmlunescape", "urlinfo", "number", "numformat", "average", "avg", "sum":
		return "Tools"
	case "upper", "lower", "title", "reverse", "trim", "length", "wordcount", "linecount", "words", "dedupe", "repeat", "replace", "cleantext", "noemoji", "alternating", "bold", "italic", "strike", "mono", "blockquote", "slug", "initials", "linesort", "stripspaces", "singleline", "removeempty", "uniquelines", "snake", "kebab", "camel", "wordfreq", "mask", "initialcase", "removevowels", "morse", "rot13text", "rot13str":
		return "Text Tools"
	case "coinflip", "dice", "8ball", "rate", "ship", "truth", "dare", "compliment", "motivate", "joke", "rps", "fortune", "riddle", "yesno", "emojirandom", "clap", "cheer", "goodnight", "goodmorning", "roses", "coffee":
		return "Fun"
	case "botinfo", "serverinfo", "commands", "categories", "health", "timezone", "memoryinfo", "eventstats", "prefixinfo", "pluginlist", "sessionstatus":
		return "Info"
	case "tiktok", "ig", "yt":
		return "Downloader"
	case "groupinfo", "groupmembers", "groupadmins", "groupcount", "groupid", "tagall", "grouplink", "grouprequests", "grouphelp", "promote", "demote", "kick", "add", "setname", "setdesc", "closegroup", "opengroup", "group", "groupapprove", "groupreject", "resetgrouplink", "setgroupname", "setgroupdesc", "groupannounce", "grouplock", "joinapproval", "addmode", "leavegroup":
		return "Group & Moderasi"
	case "produk", "addproduk", "buy", "orders", "delproduk", "editproduk", "cancelorder":
		return "Store"
	case "profile", "daily":
		return "RPG"
	case "tebakangka", "werewolf":
		return "Games"
	case "owner", "status", "plugins", "reloadplugins", "runtime", "gc", "eval", "exec", "evalhelp":
		return "Owner"
	default:
		if strings.HasPrefix(name, "group") || strings.HasPrefix(name, "promote") || strings.HasPrefix(name, "demote") || strings.HasPrefix(name, "approve") || strings.HasPrefix(name, "reject") || name == "kick" || name == "add" {
			return "Group & Moderasi"
		}
		return "Lainnya"
	}
}

// detectPrefixDisplay returns a representative literal prefix for menus/help.
// For a regex character class it uses the first configured character.
func detectPrefixDisplay(configured string) string {
	p := strings.TrimSpace(configured)
	if p == "" {
		return "."
	}
	if strings.HasPrefix(p, "^") {
		if _, err := regexp.Compile(p); err != nil {
			return "."
		}
		if strings.HasPrefix(p, "^[") {
			end := strings.Index(p, "]")
			if end > 2 {
				class := strings.TrimPrefix(p[2:end], "^")
				r, _ := firstPrefixRune(class)
				if r != 0 {
					return string(r)
				}
			}
		}
		literal := strings.TrimPrefix(p, "^")
		literal = strings.TrimPrefix(literal, `\`)
		if literal != "" && !strings.ContainsRune("[]()|*+?{}", rune(literal[0])) {
			r, _ := firstPrefixRune(literal)
			if r != 0 {
				return string(r)
			}
		}
		return "."
	}
	return p
}

func firstPrefixRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}

// stripPrefix supports literal prefixes (including regex metacharacters such
// as "."), and explicitly anchored regex patterns beginning with "^".
// Regex matches must start at byte zero; invalid patterns fail closed.
func stripPrefix(input, configured string) (string, string, bool) {
	input = strings.TrimLeftFunc(input, unicode.IsSpace)
	p := strings.TrimSpace(configured)
	if p == "" {
		p = "."
	}
	if strings.HasPrefix(p, "^") {
		re, err := regexp.Compile(p)
		if err != nil {
			return "", "", false
		}
		loc := re.FindStringIndex(input)
		if loc == nil || loc[0] != 0 || loc[1] == 0 {
			return "", "", false
		}
		return input[loc[1]:], input[:loc[1]], true
	}
	if strings.HasPrefix(input, p) {
		return input[len(p):], p, true
	}
	return "", "", false
}

// DisplayPrefix is intended for user-facing help and menu labels. It prefers
// the literal prefix that was most recently matched on an incoming command,
// so when the user types "#menu" the menus show "#menu" instead of ".".
func (r *Registry) DisplayPrefix() string {
	if r == nil {
		return "."
	}
	r.lastUsedMu.RLock()
	if r.lastUsed != "" {
		lu := r.lastUsed
		r.lastUsedMu.RUnlock()
		return lu
	}
	r.lastUsedMu.RUnlock()
	if r.prefixDisplay != "" {
		return r.prefixDisplay
	}
	return detectPrefixDisplay(r.Prefix)
}

// SetLastUsedPrefix records the literal prefix actually matched on an incoming
// command so subsequent menus reflect what the user types.
func (r *Registry) SetLastUsedPrefix(p string) {
	if r == nil || strings.TrimSpace(p) == "" {
		return
	}
	r.lastUsedMu.Lock()
	r.lastUsed = p
	r.lastUsedMu.Unlock()
}

// LastUsedPrefix returns the most recently matched literal prefix (may be empty).
func (r *Registry) LastUsedPrefix() string {
	if r == nil {
		return ""
	}
	r.lastUsedMu.RLock()
	defer r.lastUsedMu.RUnlock()
	return r.lastUsed
}

// RegisterPoll associates a poll creation message ID with the command that
// created it, plus the option labels, so vote events for that poll can be
// routed back to the command and mapped to human-readable labels.
func (r *Registry) RegisterPoll(pollID, commandName string, options ...string) {
	r.registerPoll(pollID, commandName, "", options)
}

// RegisterPollCreation records a poll creation the bot observed in a chat (not
// created by a command) so subsequent votes on it are detected and labeled.
// commandName is left empty to mark it as a user-created poll.
func (r *Registry) RegisterPollCreation(pollID, question string, options []string) {
	r.registerPoll(pollID, "", question, options)
}

func (r *Registry) registerPoll(pollID, commandName, question string, options []string) {
	if r == nil || strings.TrimSpace(pollID) == "" {
		return
	}
	r.pollMu.Lock()
	defer r.pollMu.Unlock()
	if r.polls == nil {
		r.polls = make(map[string]*TrackedPoll)
	}
	opts := make([]string, 0, len(options))
	for _, o := range options {
		if t := strings.TrimSpace(o); t != "" {
			opts = append(opts, t)
		}
	}
	r.polls[strings.TrimSpace(pollID)] = &TrackedPoll{
		Command:   strings.ToLower(strings.TrimSpace(commandName)),
		Question:  strings.TrimSpace(question),
		Options:   opts,
		CreatedAt: time.Now(),
	}
}

// LookupPoll returns the tracked poll metadata for a poll creation message ID
// (and true), or nil / false if the poll was never observed by the bot.
func (r *Registry) LookupPoll(pollID string) (*TrackedPoll, bool) {
	if r == nil || strings.TrimSpace(pollID) == "" {
		return nil, false
	}
	r.pollMu.RLock()
	defer r.pollMu.RUnlock()
	if r.polls == nil {
		return nil, false
	}
	p, ok := r.polls[strings.TrimSpace(pollID)]
	return p, ok
}

// PollOptions returns the option labels stored for a tracked poll (and true),
// or nil / false if the poll is unknown. Used to map vote hashes back to labels.
func (r *Registry) PollOptions(pollID string) ([]string, bool) {
	p, ok := r.LookupPoll(pollID)
	if !ok || p == nil {
		return nil, false
	}
	return p.Options, true
}

// ForgetPoll removes a tracked poll (for example after the poll expired).
func (r *Registry) ForgetPoll(pollID string) {
	if r == nil {
		return
	}
	r.pollMu.Lock()
	defer r.pollMu.Unlock()
	if r.polls != nil {
		delete(r.polls, strings.TrimSpace(pollID))
	}
}

// TrackedPolls returns a snapshot of all tracked poll IDs and their metadata.
func (r *Registry) TrackedPolls() map[string]*TrackedPoll {
	if r == nil {
		return map[string]*TrackedPoll{}
	}
	r.pollMu.RLock()
	defer r.pollMu.RUnlock()
	out := make(map[string]*TrackedPoll, len(r.polls))
	for k, v := range r.polls {
		out[k] = v
	}
	return out
}

func StripPrefix(input, configured string) (string, string, bool) {
	return stripPrefix(input, configured)
}

// Execute returns handled=false for ordinary chat messages. It returns true
// only when the configured command prefix was present.
func (r *Registry) Execute(c *Context, input string) (bool, error) {
	if r == nil || c == nil {
		return false, fmt.Errorf("command registry/context nil")
	}
	body, usedPrefix, ok := stripPrefix(input, r.Prefix)
	if !ok {
		return false, nil
	}
	// Remember the literal prefix the user actually typed so menus/help use it.
	r.SetLastUsedPrefix(usedPrefix)
	body = strings.TrimSpace(body)
	if body == "" {
		return true, nil
	}
	parts := strings.Fields(body)
	name := strings.ToLower(parts[0])
	raw := ""
	if len(parts) > 1 {
		// Keep user spacing in RawArgs while safely locating the command token.
		trimmed := strings.TrimLeftFunc(body[len(parts[0]):], unicode.IsSpace)
		raw = strings.TrimSpace(trimmed)
	}
	cmd, found := r.Get(name)
	if !found {
		// Similarity-based "did you mean" using the full command registry
		// (names + aliases). Threshold 0.6 keeps the suggestions relevant;
		// we never recommend a command whose similarity is below the cutoff.
		suggestions := r.SuggestBySimilarity(name, 0.6, 3)
		// Prefer buttons for "did you mean" so the user can tap to run the
		// closest command. Falls back to a plain text hint when buttons are
		// unavailable (e.g. no interactive socket wired).
		if c.ReplyButtons != nil && len(suggestions) > 0 {
			btns := make([]ButtonSpec, 0, len(suggestions))
			for _, s := range suggestions {
				btns = append(btns, ButtonSpec{Text: usedPrefix + s.Name, ID: s.Name})
			}
			return true, c.ReplyButtons("Perintah belum tersedia. Mungkin maksud kamu:", "", btns)
		}
		// Convert the "not found" path into an actionable instruction: tell the
		// user how to discover the right command instead of stopping at "error".
		// Each suggestion carries a one-line usage example pulled from the
		// command's Description so the user knows what it does.
		message := "Perintah *" + name + "* tidak dikenal.\n\nCara melanjutkan:\n• Ketik " + usedPrefix + "menu untuk melihat semua kategori.\n• Ketik " + usedPrefix + "help <nama> untuk panduan singkat sebuah perintah.\n• Periksa ejaan; prefix aktif adalah \"" + usedPrefix + "\"."
		if len(suggestions) > 0 {
			message += "\n\nMungkin maksud kamu:"
			for _, s := range suggestions {
				message += "\n• " + r.SuggestExample(usedPrefix, s.Name)
			}
		}
		if c.Reply != nil {
			return true, c.Reply(message)
		}
		return true, nil
	}
	if cmd.OwnerOnly && !c.IsOwner {
		if c.Reply != nil {
			return true, c.Reply("Perintah ini khusus owner.")
		}
		return true, nil
	}
	if cmd.AdminOnly && !c.IsAdmin {
		if c.Reply != nil {
			return true, c.Reply("Perintah ini khusus admin.")
		}
		return true, nil
	}
	if cmd.VIPOnly && !c.IsVIP && !c.IsOwner {
		if c.Reply != nil {
			return true, c.Reply("Perintah ini khusus user VIP.")
		}
		return true, nil
	}
	if cmd.PremiumOnly && !c.IsPremium && !c.IsVIP && !c.IsOwner {
		if c.Reply != nil {
			return true, c.Reply("Perintah ini khusus user Premium.")
		}
		return true, nil
	}
	if cmd.EnterpriseOnly && !c.IsEnterprise && !c.IsOwner {
		if c.Reply != nil {
			return true, c.Reply("Perintah ini khusus user Enterprise.")
		}
		return true, nil
	}
	// Daily limit (default 1000/day) applies to every command. Owners and admins
	// are exempt. A command may declare a higher LimitCost; otherwise the cost
	// defaults to 1 per invocation.
	if !c.IsOwner && !c.IsAdmin {
		cost := cmd.LimitCost
		if cost <= 0 {
			cost = 1
		}
		if c.LimitRemaining < cost {
			if c.Reply != nil {
				return true, c.Reply(fmt.Sprintf("Limit harian tidak cukup. Dibutuhkan %d, tersisa %d. Limit direset tiap hari (1000/hari).", cost, c.LimitRemaining))
			}
			return true, nil
		}
		if c.ConsumeLimit != nil {
			if err := c.ConsumeLimit(cost); err != nil {
				return true, err
			}
		}
	}
	if cmd.GroupOnly && !c.IsGroup {
		if c.Reply != nil {
			return true, c.Reply("Perintah ini hanya bisa digunakan di grup.")
		}
		return true, nil
	}
	c.RawArgs = raw
	c.Args = nil
	if raw != "" {
		c.Args = strings.Fields(raw)
	}
	return true, cmd.Handler(c)
}

// Suggest returns the closest registered command when its edit distance is small.
// It is advisory only: misspelled commands are never executed automatically.
func (r *Registry) Suggest(input string, maxDistance int) string {
	if r == nil {
		return ""
	}
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return ""
	}
	if maxDistance < 1 {
		maxDistance = 1
	}
	best, bestDistance := "", maxDistance+1
	for _, cmd := range r.List() {
		candidates := append([]string{cmd.Name}, cmd.Aliases...)
		for _, candidate := range candidates {
			d := editDistance(input, strings.ToLower(candidate))
			if d < bestDistance {
				best, bestDistance = candidate, d
			}
		}
	}
	if bestDistance > maxDistance || best == input {
		return ""
	}
	return best
}

// SuggestList returns up to limit command names whose edit distance to input is
// <= maxDistance, sorted by closeness then alphabetically. Used to render
// "did you mean" buttons.
func (r *Registry) SuggestList(input string, maxDistance, limit int) []string {
	if r == nil {
		return nil
	}
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return nil
	}
	if maxDistance < 1 {
		maxDistance = 1
	}
	if limit < 1 {
		limit = 3
	}
	type cand struct {
		name string
		dist int
	}
	var out []cand
	seen := make(map[string]bool)
	for _, cmd := range r.List() {
		candidates := append([]string{cmd.Name}, cmd.Aliases...)
		for _, candidate := range candidates {
			c := strings.ToLower(candidate)
			if seen[c] {
				continue
			}
			d := editDistance(input, c)
			if d <= maxDistance && c != input {
				seen[c] = true
				out = append(out, cand{name: candidate, dist: d})
			}
		}
	}
	// Sort by distance then name.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if out[j].dist < out[j-1].dist || (out[j].dist == out[j-1].dist && out[j].name < out[j-1].name) {
				out[j], out[j-1] = out[j-1], out[j]
			} else {
				break
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	res := make([]string, len(out))
	for i, c := range out {
		res[i] = c.name
	}
	return res
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, ca := range ra {
		curr := make([]int, len(rb)+1)
		curr[0] = i + 1
		for j, cb := range rb {
			cost := 0
			if ca != cb {
				cost = 1
			}
			curr[j+1] = minInt(curr[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = curr
	}
	return prev[len(rb)]
}

// SuggestionResult is one ranked "did you mean" entry returned by
// SuggestBySimilarity. Score is 0..1 (higher = closer).
type SuggestionResult struct {
	Name  string
	Alias string // empty when the match is the primary name
	Score float64
}

// SuggestBySimilarity ranks every registered command (by name AND alias) by
// normalized similarity to the input and returns the top `limit` whose score
// is >= threshold. Use this instead of SuggestList when you want richer
// "did you mean" output: it considers prefixes (e.g. "men" -> "menu"),
// transpositions, and partial matches, not just edit distance.
//
// threshold defaults to 0.6 when zero/negative; limit defaults to 5.
func (r *Registry) SuggestBySimilarity(input string, threshold float64, limit int) []SuggestionResult {
	if r == nil {
		return nil
	}
	if threshold <= 0 {
		threshold = 0.6
	}
	if limit < 1 {
		limit = 5
	}
	in := strings.ToLower(strings.TrimSpace(input))
	if in == "" {
		return nil
	}
	type cand struct {
		res SuggestionResult
	}
	var out []cand
	seen := map[string]bool{}
	for _, cmd := range r.List() {
		candidates := append([]string{cmd.Name}, cmd.Aliases...)
		for _, candidate := range candidates {
			c := strings.ToLower(candidate)
			if c == in || seen[c] {
				continue
			}
			seen[c] = true
			score := similarityScore(in, c)
			if score >= threshold {
				res := SuggestionResult{Name: cmd.Name, Score: score}
				if c != strings.ToLower(cmd.Name) {
					res.Alias = candidate
				}
				out = append(out, cand{res: res})
			}
		}
	}
	// Sort by score desc then name asc.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if out[j].res.Score > out[j-1].res.Score ||
				(out[j].res.Score == out[j-1].res.Score && out[j].res.Name < out[j-1].res.Name) {
				out[j], out[j-1] = out[j-1], out[j]
			} else {
				break
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	res := make([]SuggestionResult, len(out))
	for i, c := range out {
		res[i] = c.res
	}
	return res
}

// similarityScore returns a 0..1 closeness score between two strings. It
// combines normalized Levenshtein (1 - dist/maxLen) with a prefix bonus so
// short typos like "men" -> "menu" score high without false positives.
func similarityScore(a, b string) float64 {
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	if maxLen == 0 {
		return 0
	}
	dist := editDistance(a, b)
	score := 1 - float64(dist)/float64(maxLen)
	// Prefix bonus: when the shorter string is a prefix of the longer one
	// (e.g. "men" / "menu"), the edit distance is small but the relative
	// penalty can still push the score below the threshold. Bump it up.
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		score += 0.15
	}
	// Substring bonus: when one is contained in the other (e.g. "men"
	// inside "menu"), the typo is almost certainly the intended command.
	if strings.Contains(a, b) || strings.Contains(b, a) {
		score += 0.05
	}
	if score > 1 {
		score = 1
	}
	return score
}

// SuggestExample returns a human-readable usage hint for a suggestion, e.g.
// "men" -> ".menu <arg>" or ".owner". Falls back to just the name when no
// description is available.
func (r *Registry) SuggestExample(prefix, name string) string {
	if r == nil {
		return prefix + name
	}
	cmd, ok := r.Get(name)
	if !ok {
		return prefix + name
	}
	ex := prefix + name
	if cmd.Description != "" {
		ex += "  —  " + cmd.Description
	}
	return ex
}

func minInt(values ...int) int {
	m := values[0]
	for _, v := range values[1:] {
		if v < m {
			m = v
		}
	}
	return m
}
