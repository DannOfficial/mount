package core

import (
	"fmt"
	"strings"
	"time"
)

type DecorationStyle struct {
	HeaderOpen  string
	HeaderClose string
	Before      string
	Footer      string
	Accent      string
}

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
func (a *App) DecorHeader(emoji, title string) string {
	d := a.Decor()
	title = strings.TrimSpace(title)
	if title == "" {
		title = a.Name
	}
	_ = emoji
	return d.HeaderOpen + title + d.HeaderClose
}
func (a *App) DecorLine(emoji, text string) string {
	d := a.Decor()
	_ = emoji
	return d.Before + " " + text
}
func (a *App) DecorSection(emoji, title string) string {
	d := a.Decor()
	_ = emoji
	title = strings.TrimSpace(title)
	if title == "" {
		return d.Before + " * *"
	}
	return d.Before + " *" + title + "*"
}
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
func (a *App) DecorFooter() string {
	footer := strings.TrimSpace(a.Footer)
	if footer == "" {
		footer = "Powered by " + a.Name
	}
	return "╰━━「 " + footer + " 」━━╯"
}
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
