package core

import (
	"fmt"
	"strings"
	"time"
)

// DecorationStyle centralizes the visual chrome used across all bot replies.
// The defaults produce a rounded "card" with emoji accents instead of the flat
// ASCII box used previously.
type DecorationStyle struct {
	HeaderOpen  string
	HeaderClose string
	Before      string
	Footer      string
	Accent      string
}

// Decor returns the active decoration style, falling back to a polished default
// when the runtime fields are empty so replies never look unstyled.
func (a *App) Decor() DecorationStyle {
	d := DecorationStyle{
		HeaderOpen:  a.HeaderOpen,
		HeaderClose: a.HeaderClose,
		Before:      a.Before,
		Footer:      a.Footer,
		Accent:      "",
	}
	if strings.TrimSpace(d.HeaderOpen) == "" {
		d.HeaderOpen = "╭━━「 "
	}
	if strings.TrimSpace(d.HeaderClose) == "" {
		d.HeaderClose = " 」━━╮"
	}
	if strings.TrimSpace(d.Before) == "" {
		d.Before = "┃"
	}
	if strings.TrimSpace(d.Footer) == "" {
		d.Footer = "Powered by " + a.Name
	}
	return d
}

// DecorHeader builds a single-line titled header banner, e.g.
//
//	╭━━「 MOUNTBOT MENU 」━━╮
//
// The emoji parameter is accepted for backward compatibility but ignored: the
// bot no longer renders emoji accents in any feature.
func (a *App) DecorHeader(emoji, title string) string {
	d := a.Decor()
	title = strings.TrimSpace(title)
	if title == "" {
		title = a.Name
	}
	_ = emoji
	return d.HeaderOpen + title + d.HeaderClose
}

// DecorLine formats a single body line with the active left rule (Before). The
// emoji parameter is ignored (no emoji accents anywhere).
func (a *App) DecorLine(emoji, text string) string {
	d := a.Decor()
	_ = emoji
	return d.Before + " " + text
}

// DecorSection returns a category sub-header inside the card body (no emoji).
func (a *App) DecorSection(emoji, title string) string {
	d := a.Decor()
	_ = emoji
	title = strings.TrimSpace(title)
	if title == "" {
		return d.Before + " * *"
	}
	return d.Before + " *" + title + "*"
}

// DecorItem renders a command/option row indented under a section.
func (a *App) DecorItem(prefix, name, desc string, last bool) string {
	d := a.Decor()
	bullet := "├"
	if last {
		bullet = "└"
	}
	name = strings.TrimSpace(name)
	desc = strings.TrimSpace(desc)
	if desc == "" {
		return fmt.Sprintf("%s   %s %s", d.Before, bullet, prefix+name)
	}
	return fmt.Sprintf("%s   %s %s — %s", d.Before, bullet, prefix+name, desc)
}

// DecorFooter builds the closing banner line, e.g.
//
//	╰━━「 Powered by MountBot 」━━╯
func (a *App) DecorFooter() string {
	footer := strings.TrimSpace(a.Footer)
	if footer == "" {
		footer = "Powered by " + a.Name
	}
	return "╰━━「 " + footer + " 」━━╯"
}

// DecorCard assembles a full card: header banner, blank line, body lines, and
// footer banner. Body lines are joined with newlines.
func (a *App) DecorCard(emoji, title string, body []string) string {
	var b strings.Builder
	b.WriteString(a.DecorHeader(emoji, title))
	b.WriteByte('\n')
	if len(body) > 0 {
		b.WriteString(strings.Join(body, "\n"))
		b.WriteByte('\n')
	}
	b.WriteString(a.DecorFooter())
	return b.String()
}

// DecorGreeting returns a localized Indonesian greeting based on the hour.
func DecorGreeting(t time.Time) string {
	h := t.Hour()
	switch {
	case h >= 4 && h < 11:
		return "pagi"
	case h >= 11 && h < 15:
		return "siang"
	case h >= 15 && h < 18:
		return "sore"
	default:
		return "malam"
	}
}
