package core

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// SendPollTracked creates a native WhatsApp poll and registers its response ID
// with the command registry so subsequent vote events are routed back to the
// owning command. Use this from command handlers (not bare SendPoll) whenever
// the poll is meant to be answered by the bot.
func (a *App) SendPollTracked(ctx context.Context, chat types.JID, question string, options []string, maxSelections int, commandName string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return fmt.Errorf("WhatsApp belum terhubung")
	}
	if a.Registry == nil {
		return fmt.Errorf("registry tidak tersedia")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	msg := a.WA.BuildPollCreation(question, options, maxSelections)
	resp, err := a.WA.SendMessage(ctx, chat, msg)
	if err != nil {
		a.logf("POLL", "tracked poll send failed chat=%s: %v", chat, err)
		return err
	}
	a.Registry.RegisterPoll(string(resp.ID), commandName, options...)
	a.logf("POLL", "tracked poll created chat=%s id=%s command=%s options=%d", chat, resp.ID, commandName, len(options))
	return nil
}

// trackPollCreation registers any poll creation the bot observes in a chat (not
// only those created by a command) so subsequent votes on it are detected and
// can be mapped back to option labels. This makes the bot respond to votes on
// polls created by other users, not just its own command polls.
func (a *App) trackPollCreation(v *events.Message) {
	if a == nil || v == nil || v.Message == nil || a.Registry == nil {
		return
	}
	// Poll creations may arrive in several wrapper variants; pick the first
	// non-nil one. V4 wraps a FutureProofMessage and is skipped intentionally.
	creation := v.Message.GetPollCreationMessage()
	if creation == nil {
		creation = v.Message.GetPollCreationMessageV2()
	}
	if creation == nil {
		creation = v.Message.GetPollCreationMessageV3()
	}
	if creation == nil {
		creation = v.Message.GetPollCreationMessageV5()
	}
	if creation == nil {
		creation = v.Message.GetPollCreationMessageV6()
	}
	if creation == nil {
		return
	}
	rawOpts := creation.GetOptions()
	names := make([]string, 0, len(rawOpts))
	for _, o := range rawOpts {
		if o == nil {
			continue
		}
		if n := strings.TrimSpace(o.GetOptionName()); n != "" {
			names = append(names, n)
		}
	}
	question := strings.TrimSpace(creation.GetName())
	a.Registry.RegisterPollCreation(string(v.Info.ID), question, names)
	a.logf("POLL", "poll creation tracked chat=%s id=%s question=%q options=%d", v.Info.Chat, v.Info.ID, question, len(names))
}

// mapVoteToLabels maps decrypted vote option hashes back to their human-readable
// labels using the option names stored when the poll creation was tracked.
// WhatsApp identifies a chosen option by SHA-256(optionName); unmatched hashes
// (e.g. when the creation was never observed) are silently dropped.
func mapVoteToLabels(selected [][]byte, names []string) []string {
	if len(selected) == 0 || len(names) == 0 {
		return nil
	}
	digests := make(map[string]string, len(names))
	for _, n := range names {
		h := sha256.Sum256([]byte(n))
		digests[string(h[:])] = n
	}
	out := make([]string, 0, len(selected))
	for _, sel := range selected {
		if len(sel) == 0 {
			continue
		}
		if label, ok := digests[string(sel)]; ok {
			out = append(out, label)
		}
	}
	return out
}

// handlePollVote decrypts an incoming PollUpdateMessage and acknowledges the
// voter with their selected option labels. Votes are detected for ANY tracked
// poll (command-created or user-created); for untracked polls the bot still
// decrypts and confirms receipt, so polling is always detected.
func (a *App) handlePollVote(v *events.Message) {
	if a == nil || v == nil || v.Message == nil || a.Registry == nil {
		return
	}
	poll := v.Message.GetPollUpdateMessage()
	if poll == nil {
		return
	}
	parent := poll.GetPollCreationMessageKey()
	parentID := ""
	if parent != nil {
		parentID = strings.TrimSpace(parent.GetID())
	}
	sender := normalizeNumber(v.Info.Sender.User)
	alt := normalizeNumber(v.Info.SenderAlt.User)
	if sender == "" || a.IsAdmin(alt) {
		sender = alt
	}
	tracked, _ := a.Registry.LookupPoll(parentID)
	var names []string
	var question, ownerTag string
	if tracked != nil {
		names = tracked.Options
		question = tracked.Question
		if tracked.Command != "" {
			ownerTag = tracked.Command
		}
	}
	vote, err := a.WA.DecryptPollVote(a.waCtx(), v)
	var labels []string
	count := 0
	if err != nil {
		a.logf("POLL", "vote decrypt failed chat=%s id=%s parent=%s sender=%s: %v", v.Info.Chat, v.Info.ID, parentID, sender, err)
	} else {
		selected := vote.GetSelectedOptions()
		count = len(selected)
		labels = mapVoteToLabels(selected, names)
		a.logf("POLL", "vote detected chat=%s sender=%s parent=%s options=%d labels=%v", v.Info.Chat, sender, parentID, count, labels)
	}
	var b strings.Builder
	b.WriteString("*POLLING — ")
	b.WriteString(a.Name)
	b.WriteString("*\n")
	if question != "" {
		b.WriteString("Pertanyaan: ")
		b.WriteString(question)
		b.WriteString("\n")
	}
	b.WriteString("Pemilih: @")
	b.WriteString(sender)
	b.WriteString("\n")
	if ownerTag != "" {
		b.WriteString("Poll command: ")
		b.WriteString(ownerTag)
		b.WriteString("\n")
	}
	switch {
	case len(labels) > 0:
		b.WriteString("Pilihan: ")
		b.WriteString(strings.Join(labels, ", "))
		b.WriteString("\n")
		b.WriteString(fmt.Sprintf("Total opsi dipilih: %d", count))
	case count > 0:
		b.WriteString(fmt.Sprintf("Suara diterima (%d opsi terpilih). Terima kasih sudah voting!", count))
	default:
		b.WriteString("Suara kamu terdeteksi. Terima kasih sudah voting!")
	}
	ack := b.String()
	if !v.Info.IsFromMe {
		if err := a.SendCommandReplyQuoted(a.waCtx(), v, ack); err != nil {
			a.logf("POLL", "vote acknowledgment failed chat=%s: %v", v.Info.Chat, err)
		}
	}

	// Poll-as-launcher: when a selected option label matches a registered command
	// (by name or alias), dispatch that command in the poll's chat as if the
	// voter typed it. Votes whose labels are not commands stay informational.
	//
	// Permission is enforced by Registry.Execute (OwnerOnly/AdminOnly/etc.) —
	// here we only translate the label into a registered command name and let
	// the standard dispatcher reject unauthorized callers. To prevent the same
	// event from being dispatched twice (e.g. duplicate PollUpdateMessage
	// arrivals on slow links) we dedupe on (vote message id, command name).
	if len(labels) > 0 && !v.Info.IsFromMe {
		prefix := a.Registry.DisplayPrefix()
		list := a.Registry.List()
		match := func(label string) (string, bool) {
			ll := strings.ToLower(strings.TrimSpace(label))
			for _, cmd := range list {
				if strings.ToLower(cmd.Name) == ll {
					return cmd.Name, true
				}
				for _, al := range cmd.Aliases {
					if strings.ToLower(al) == ll {
						return cmd.Name, true
					}
				}
			}
			return "", false
		}
		voteID := string(v.Info.ID)
		for _, label := range labels {
			name, ok := match(label)
			if !ok {
				continue
			}
			// Dedup: one (vote message, command) pair fires exactly once even
			// if the poll-update event is delivered twice by the network.
			dedupeKey := voteID + "|" + name
			if !a.pollVoteClaim(dedupeKey) {
				a.logf("POLL", "skipping duplicate poll-dispatch chat=%s sender=%s cmd=%s (already fired)", v.Info.Chat, sender, name)
				continue
			}
			input := prefix + name
			a.logf("POLL", "dispatching command from vote chat=%s sender=%s cmd=%s", v.Info.Chat, sender, name)
			ctx := a.makeCommandContext(v.Info.Chat, v.Info.Sender, sender, v.Info.IsGroup, v)
			ctx.Prefix = prefix
			go a.executeCommand(ctx, input, "poll")
		}
	}
}

// pollVoteClaims is a bounded in-memory dedupe set keyed by "voteMsgID|cmdName".
// WhatsApp can deliver a PollUpdateMessage more than once on flaky networks;
// without this guard the same vote would dispatch the bound command multiple
// times. Entries are evicted after 10 minutes (polls are short-lived).
var pollVoteClaims = struct {
	mu   sync.Mutex
	seen map[string]time.Time
}{seen: map[string]time.Time{}}

// pollVoteClaim returns true the first time the key is seen, false on every
// subsequent call within the retention window.
func (a *App) pollVoteClaim(key string) bool {
	pollVoteClaims.mu.Lock()
	defer pollVoteClaims.mu.Unlock()
	now := time.Now()
	// Evict stale entries once per few calls (cheap O(n) over a small map).
	if len(pollVoteClaims.seen) > 256 {
		for k, t := range pollVoteClaims.seen {
			if now.Sub(t) > 10*time.Minute {
				delete(pollVoteClaims.seen, k)
			}
		}
	}
	if _, ok := pollVoteClaims.seen[key]; ok {
		return false
	}
	pollVoteClaims.seen[key] = now
	return true
}

// expiredPollCleanup drops poll tracker entries older than the retention window
// so the map does not grow without bound. Polls are short-lived on WhatsApp.
func (a *App) expiredPollCleanup() {
	if a == nil || a.Registry == nil {
		return
	}
	// The registry stores only ID->command; we evict a small fraction each pass
	// by capping the total tracked polls. Votes on evicted polls simply fall
	// back to the silent path, which is the safe default.
	tracked := a.Registry.TrackedPolls()
	const maxTrackedPolls = 200
	if len(tracked) <= maxTrackedPolls {
		return
	}
	for id := range tracked {
		a.Registry.ForgetPoll(id)
		if len(a.Registry.TrackedPolls()) <= maxTrackedPolls {
			break
		}
	}
	a.logf("POLL", "cleanup evicted stale tracked polls (remaining=%d)", len(a.Registry.TrackedPolls()))
}

// StartPollCleanup launches a background goroutine that periodically trims the
// tracked-poll map. It is safe to call once at startup.
func (a *App) StartPollCleanup() {
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			a.expiredPollCleanup()
		}
	}()
}
