package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/polymorfa/hypermeow/proto/waCommon"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
)

type InteractiveButton struct {
	Name   string         `json:"name"`
	Params map[string]any `json:"params"`
}

// InteractiveMessageOptions configures the body, header, footer and buttons.
type InteractiveMessageOptions struct {
	Title      string
	ButtonText string
	Body       string
	Footer     string
	Buttons    []InteractiveButton
}

// NativeFlowButton is the friend-project compatible button definition.
type NativeFlowButton struct {
	Text   string
	ID     string
	URL    string
	Copy   string
	Phone  string
	Name   string
	Params map[string]any
}

type NativeFlowOptions struct {
	Title      string
	ButtonText string
}

type NativeFlowRow struct {
	Title       string
	Description string
	ID          string
}

type NativeFlowSection struct {
	Title string
	Rows  []NativeFlowRow
}

// InteractiveResponse normalizes Native Flow, legacy button, template and list replies.
type InteractiveResponse struct {
	Event       *events.Message
	Chat        types.JID
	Sender      types.JID
	SenderAlt   types.JID
	MessageID   string
	Kind        string
	ButtonID    string
	DisplayText string
	ButtonName  string
	Params      map[string]any
	RawJSON     string
}

var webSupportedNativeFlows = map[string]bool{
	"quick_reply": true, "cta_call": true, "cta_url": true,
	"cta_catalog": true, "catalog_message": true, "cta_copy": true,
	"galaxy_message": true, "order_status": true, "payment_reminder": true,
	"booking_confirmation": true, "payment_request": true, "api_signup": true,
	"inapp_signup": true, "cta_app": true, "form_message": true,
}

func NativeFlowButtonName(button NativeFlowButton) string {
	if name := strings.TrimSpace(button.Name); name != "" {
		return name
	}
	switch {
	case button.ID != "":
		return "quick_reply"
	case button.URL != "":
		return "cta_url"
	case button.Copy != "":
		return "cta_copy"
	case button.Phone != "":
		return "cta_call"
	default:
		return ""
	}
}

// NativeFlowProblems validates the conservative quick-reply limit.
// Keep quick replies to three buttons for compatibility across clients/accounts.
func NativeFlowProblems(buttons []NativeFlowButton) []string {
	if len(buttons) == 0 {
		return []string{"native-flow requires at least one button"}
	}
	firstName := NativeFlowButtonName(buttons[0])
	limit := 3
	var problems []string
	if len(buttons) > limit {
		problems = append(problems, fmt.Sprintf("WhatsApp Web renders at most %d buttons, got %d", limit, len(buttons)))
	}
	for _, button := range buttons {
		if strings.TrimSpace(button.Text) == "" {
			problems = append(problems, "button display text cannot be empty")
		}
		name := NativeFlowButtonName(button)
		if name == "" || !webSupportedNativeFlows[name] {
			problems = append(problems, "unsupported native-flow button: "+name)
		}
		if name == "quick_reply" && strings.TrimSpace(button.ID) == "" {
			problems = append(problems, "quick_reply button requires a non-empty id")
		}
		if name != firstName {
			problems = append(problems, "native-flow buttons in one message must use the same action type")
			break
		}
	}
	return problems
}

func stringPtr(value string) *string { return &value }
func boolPtr(value bool) *bool       { return &value }
func int32Ptr(value int32) *int32    { return &value }

// NativeFlow builds the protobuf payload in the same way as the supplied helper.go.
func NativeFlow(body, footer string, buttons []NativeFlowButton) *waE2E.Message {
	return NativeFlowWithOptions(body, footer, buttons, NativeFlowOptions{})
}

func NativeFlowWithOptions(body, footer string, buttons []NativeFlowButton, options NativeFlowOptions) *waE2E.Message {
	flowButtons := make([]*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton, 0, len(buttons)+1)
	for _, button := range buttons {
		name := NativeFlowButtonName(button)
		params := map[string]any{"display_text": button.Text}
		for k, v := range button.Params {
			params[k] = v
		}
		switch name {
		case "cta_url":
			params["url"] = button.URL
			params["merchant_url"] = button.URL
		case "cta_copy":
			params["copy_code"] = button.Copy
		case "cta_call":
			params["phone_number"] = button.Phone
		case "quick_reply":
			params["id"] = button.ID
		default:
			// Preserve caller-supplied params for form, in-app, catalog and
			// other supported Native Flow actions.
		}
		encoded, _ := json.Marshal(params)
		flowButtons = append(flowButtons, &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
			Name: stringPtr(name), ButtonParamsJSON: stringPtr(string(encoded)),
		})
	}

	// HyperMeow derives the <biz><interactive><native_flow> metadata from
	// this protobuf. Keep the trailing nameless button: it is part of the
	// wire format used by working HyperMeow Native Flow implementations and
	// prevents HTTP 405 on accounts that reject a typed-only flow stanza.
	flowButtons = append(flowButtons, &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{})

	version := int32(1)
	interactive := &waE2E.InteractiveMessage{
		Header: &waE2E.InteractiveMessage_Header{HasMediaAttachment: boolPtr(false)},
		Body:   &waE2E.InteractiveMessage_Body{Text: stringPtr(body)},
		InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
			NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				Buttons:           flowButtons,
				MessageParamsJSON: stringPtr("{}"),
				MessageVersion:    &version,
			},
		},
	}
	if footer != "" {
		interactive.Footer = &waE2E.InteractiveMessage_Footer{Text: stringPtr(footer)}
	}
	return &waE2E.Message{
		MessageContextInfo: &waE2E.MessageContextInfo{DeviceListMetadataVersion: proto.Int32(3)},
		InteractiveMessage: interactive,
	}
}

// NativeFlowListSectionsMessage builds a single_select list payload.
func NativeFlowListSectionsMessage(body, footer string, sections []NativeFlowSection, title string, buttonText ...string) *waE2E.InteractiveMessage {
	sectionJSON := make([]map[string]any, 0, len(sections))
	for _, section := range sections {
		rows := make([]map[string]string, 0, len(section.Rows))
		for _, row := range section.Rows {
			rows = append(rows, map[string]string{
				"title": row.Title, "description": row.Description, "id": row.ID,
			})
		}
		sectionJSON = append(sectionJSON, map[string]any{"title": section.Title, "rows": rows})
	}
	params := map[string]any{"title": title, "sections": sectionJSON}
	if len(buttonText) > 0 && strings.TrimSpace(buttonText[0]) != "" {
		params["buttonText"] = strings.TrimSpace(buttonText[0])
	}
	buttonParams, _ := json.Marshal(params)
	name := "single_select"
	version := int32(1)
	button := &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
		Name: stringPtr(name), ButtonParamsJSON: stringPtr(string(buttonParams)),
	}
	interactive := &waE2E.InteractiveMessage{
		Header: &waE2E.InteractiveMessage_Header{HasMediaAttachment: boolPtr(false)},
		Body:   &waE2E.InteractiveMessage_Body{Text: stringPtr(body)},
		InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
			NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				Buttons: []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
					button, {}, // trailing nameless entry used by HyperMeow's wire encoder
				},
				MessageParamsJSON: stringPtr("{}"),
				MessageVersion:    &version,
			},
		},
	}
	if footer != "" {
		interactive.Footer = &waE2E.InteractiveMessage_Footer{Text: stringPtr(footer)}
	}
	return interactive
}

func (a *App) sendNativeFlowMessage(ctx context.Context, jid types.JID, message *waE2E.Message, buttons []NativeFlowButton) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if problems := NativeFlowProblems(buttons); len(problems) > 0 {
		return fmt.Errorf("native-flow button constraints: %s", strings.Join(problems, "; "))
	}
	// Send the protobuf Native Flow without custom biz nodes. The previous
	// augmented payload was rejected by WhatsApp with server error 479.
	resp, err := a.WA.SendMessage(ctx, jid, message)
	if err != nil {
		a.logf("INTERACTIVE", "native-flow send failed chat=%s: %v", jid, err)
		return err
	}
	a.logf("INTERACTIVE", "native-flow accepted by send API chat=%s messageID=%s buttons=%d (display/delivery must be verified on recipient)", jid, resp.ID, len(buttons))
	return nil
}

// SendNativeFlow sends native-flow buttons with the additional WhatsApp biz/native_flow nodes.
func (a *App) SendNativeFlow(ctx context.Context, jid types.JID, opts InteractiveMessageOptions) error {
	if strings.TrimSpace(opts.Body) == "" {
		return errors.New("interactive body tidak boleh kosong")
	}
	nativeButtons := make([]NativeFlowButton, 0, len(opts.Buttons))
	for i, button := range opts.Buttons {
		params := button.Params
		if params == nil {
			params = map[string]any{}
		}
		display, _ := params["display_text"].(string)
		item := NativeFlowButton{Text: display}
		item.Name = button.Name
		item.Params = make(map[string]any, len(params))
		for k, v := range params {
			item.Params[k] = v
		}
		switch button.Name {
		case "quick_reply":
			item.ID, _ = params["id"].(string)
		case "cta_url":
			item.URL, _ = params["url"].(string)
		case "cta_copy":
			item.Copy, _ = params["copy_code"].(string)
		case "cta_call":
			item.Phone, _ = params["phone_number"].(string)
		default:
			if !webSupportedNativeFlows[button.Name] {
				return fmt.Errorf("button ke-%d memakai action yang tidak didukung: %s", i+1, button.Name)
			}
		}
		if display == "" {
			return fmt.Errorf("button ke-%d: display_text wajib diisi", i+1)
		}
		nativeButtons = append(nativeButtons, item)
	}
	if problems := NativeFlowProblems(nativeButtons); len(problems) > 0 {
		return fmt.Errorf("native-flow button constraints: %s", strings.Join(problems, "; "))
	}
	message := NativeFlowWithOptions(opts.Body, opts.Footer, nativeButtons, NativeFlowOptions{
		Title: opts.Title, ButtonText: opts.ButtonText,
	})
	return a.sendNativeFlowMessage(ctx, jid, message, nativeButtons)
}

// SendNativeFlowWithOptions mirrors the helper API provided by your friend.
func (a *App) SendNativeFlowWithOptions(ctx context.Context, jid types.JID, body string, buttons []NativeFlowButton, options NativeFlowOptions) error {
	if strings.TrimSpace(body) == "" {
		return errors.New("interactive body tidak boleh kosong")
	}
	if problems := NativeFlowProblems(buttons); len(problems) > 0 {
		return fmt.Errorf("native-flow button constraints: %s", strings.Join(problems, "; "))
	}
	message := NativeFlowWithOptions(body, a.footerText(), buttons, options)
	return a.sendNativeFlowMessage(ctx, jid, message, buttons)
}

// SendCommandReply standardizes plugin replies: decorated content plus quick
// actions. If the account rejects native-flow payloads, it safely falls back to
// decorated plain text so command execution is never lost.
// defaultReplyButtons returns the quick_reply button attached to every command
// reply so each response is actionable. Clicking it runs the "menu" command via
// executeButtonFallback. Per-feature callers may pass their own buttons to
// SendReplyButtons / SendReplyButtonsQuoted.
func (a *App) defaultReplyButtons() []NativeFlowButton {
	return []NativeFlowButton{{Text: "Menu", ID: "menu"}}
}

// SendReplyButtons sends body as a Native Flow interactive message carrying the
// given buttons (all the same action type, max 3). If the interactive send is
// rejected, it falls back to a plain text send so the message always lands.
func (a *App) SendReplyButtons(ctx context.Context, chat types.JID, body, footer string, buttons []NativeFlowButton) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.WA != nil && a.WA.IsConnected() && len(buttons) > 0 {
		if _, err := a.WA.SendMessage(ctx, chat, NativeFlow(body, footer, buttons)); err != nil {
			a.logf("SEND", "button reply failed chat=%s: %v (fallback plain)", chat, err)
			return a.SendText(ctx, chat, body)
		}
		return nil
	}
	return a.SendText(ctx, chat, body)
}

// SendReplyButtonsQuoted is like SendReplyButtons but quotes the incoming event
// (ContextInfo set on the interactive message). Falls back to plain text.
func (a *App) SendReplyButtonsQuoted(ctx context.Context, event *events.Message, body, footer string, buttons []NativeFlowButton) error {
	if event == nil {
		return errors.New("quoted event tidak tersedia")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if a.WA != nil && a.WA.IsConnected() && len(buttons) > 0 {
		msg := NativeFlow(body, footer, buttons)
		if msg.InteractiveMessage != nil {
			msg.InteractiveMessage.ContextInfo = quotedContext(event)
		}
		if _, err := a.WA.SendMessage(ctx, event.Info.Chat, msg); err != nil {
			a.logf("SEND", "button quoted reply failed chat=%s: %v (fallback plain)", event.Info.Chat, err)
			return a.SendText(ctx, event.Info.Chat, body)
		}
		return nil
	}
	return a.SendText(ctx, event.Info.Chat, body)
}

func (a *App) SendCommandReply(ctx context.Context, jid types.JID, body string) error {
	if a == nil {
		return errors.New("app tidak tersedia")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("pesan tidak boleh kosong")
	}
	before, open, close := strings.TrimSpace(a.Before), a.HeaderOpen, a.HeaderClose
	if before == "" {
		before = "│"
	}
	if open == "" {
		open = "╭──〔"
	}
	if close == "" {
		close = "〕──╮"
	}
	message := fmt.Sprintf("%s %s %s %s\n%s", before, open, a.Name, close, body)
	footer := strings.TrimSpace(a.footerText())
	// Watermark (footer) is rendered ONCE: as the interactive message footer.
	// Do not append it to the body — that would duplicate the watermark.
	if ctx == nil {
		ctx = context.Background()
	}
	// Every reply carries an actionable button (Native Flow). Falls back to plain
	// text if the interactive send is rejected. No ContextInfo/ExternalAdReply.
	return a.SendReplyButtons(ctx, jid, message, footer, a.defaultReplyButtons())
}

// SendCommandReplyQuoted attaches the incoming message as quoted context.
func (a *App) SendCommandReplyQuoted(ctx context.Context, event *events.Message, body string) error {
	if a == nil || event == nil || a.WA == nil {
		return errors.New("app atau quoted event tidak tersedia")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("pesan tidak boleh kosong")
	}
	before, open, close := strings.TrimSpace(a.Before), a.HeaderOpen, a.HeaderClose
	if before == "" {
		before = "│"
	}
	if open == "" {
		open = "╭──〔"
	}
	if close == "" {
		close = "〕──╮"
	}
	message := fmt.Sprintf("%s %s %s %s\n%s", before, open, a.Name, close, body)
	footer := strings.TrimSpace(a.footerText())
	// Watermark rendered once via the interactive footer (no body duplication).
	if ctx == nil {
		ctx = context.Background()
	}
	// Quoted reply carrying an actionable button. Falls back to plain text.
	return a.SendReplyButtonsQuoted(ctx, event, message, footer, a.defaultReplyButtons())
}

// SendCommandReplyMentions sends a plain-text decorated response with mention metadata.
// Interactive controls are sent only when a caller explicitly requests them.
func (a *App) SendCommandReplyMentions(ctx context.Context, jid types.JID, body string, mentions []string) error {
	if a == nil {
		return errors.New("app tidak tersedia")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("pesan tidak boleh kosong")
	}
	before, open, close := strings.TrimSpace(a.Before), a.HeaderOpen, a.HeaderClose
	if before == "" {
		before = "│"
	}
	if open == "" {
		open = "╭──〔"
	}
	if close == "" {
		close = "〕──╮"
	}
	// Watermark is appended exactly once at the end of the plain text body
	// because mentions use SendTextMentions (no interactive footer slot).
	message := fmt.Sprintf("%s %s %s %s\n%s", before, open, a.Name, close, body)
	if footer := strings.TrimSpace(a.footerText()); footer != "" {
		message += "\n\n" + footer
	}
	return a.SendTextMentions(ctx, jid, message, mentions)
}

func (a *App) SendCommandReplyMentionsQuoted(ctx context.Context, event *events.Message, body string, mentions []string) error {
	if a == nil || event == nil || a.WA == nil {
		return errors.New("app atau quoted event tidak tersedia")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("pesan tidak boleh kosong")
	}
	before, open, close := strings.TrimSpace(a.Before), a.HeaderOpen, a.HeaderClose
	if before == "" {
		before = "│"
	}
	if open == "" {
		open = "╭──〔"
	}
	if close == "" {
		close = "〕──╮"
	}
	// Watermark appended exactly once (mentions path has no interactive footer).
	message := fmt.Sprintf("%s %s %s %s\n%s", before, open, a.Name, close, body)
	if footer := strings.TrimSpace(a.footerText()); footer != "" {
		message += "\n\n" + footer
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ci := quotedContext(event)
	ci.MentionedJID = mentions
	_, err := a.WA.SendMessage(ctx, event.Info.Chat, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: stringPtr(message), ContextInfo: ci}})
	return err
}

func (a *App) footerText() string {
	if a == nil {
		return ""
	}
	// FooterEnabled toggles whether the watermark is appended at all. When
	// false the bot replies with no footer line (no watermark), which is the
	// "use footer: off" dashboard option.
	a.settingsMu.RLock()
	enabled := a.FooterEnabled
	a.settingsMu.RUnlock()
	if !enabled {
		return ""
	}
	return a.Footer
}

func quotedContext(event *events.Message) *waE2E.ContextInfo {
	if event == nil {
		return nil
	}
	contextInfo := &waE2E.ContextInfo{StanzaID: stringPtr(string(event.Info.ID)), RemoteJID: stringPtr(event.Info.Chat.String())}
	if event.Info.IsGroup {
		contextInfo.Participant = stringPtr(event.Info.Sender.String())
	}
	return contextInfo
}

// SendNativeFlowQuoted sends a Native Flow message with quoted-message context.
func (a *App) SendNativeFlowQuoted(ctx context.Context, event *events.Message, body string, buttons []NativeFlowButton) error {
	if event == nil {
		return errors.New("event pesan tidak boleh nil")
	}
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if problems := NativeFlowProblems(buttons); len(problems) > 0 {
		return fmt.Errorf("native-flow button constraints: %s", strings.Join(problems, "; "))
	}
	message := NativeFlow(body, "", buttons)
	message.GetInteractiveMessage().ContextInfo = quotedContext(event)
	return a.sendNativeFlowMessage(ctx, event.Info.Chat, message, buttons)
}

// SendNativeFlowSingleSelect sends a native-flow single-select list.
func (a *App) SendNativeFlowSingleSelect(ctx context.Context, jid types.JID, body string, sections []NativeFlowSection, title string, quoted ...*events.Message) error {
	var quote *events.Message
	if len(quoted) > 0 {
		quote = quoted[0]
	}
	buttonText := title
	if strings.TrimSpace(buttonText) == "" {
		buttonText = "Pilih"
	}
	return a.SendNativeFlowSingleSelectOptions(ctx, jid, body, sections, title, buttonText, quote)
}

// SendNativeFlowSingleSelectOptions sends a WhatsApp single-select Native Flow.
// It deliberately sends only the protobuf InteractiveMessage. Custom biz
// AdditionalNodes were previously rejected by WhatsApp with error 479.
func (a *App) SendNativeFlowSingleSelectOptions(ctx context.Context, jid types.JID, body string, sections []NativeFlowSection, title, buttonText string, quoted *events.Message) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if strings.TrimSpace(body) == "" {
		return errors.New("single-select body tidak boleh kosong")
	}
	if strings.TrimSpace(title) == "" {
		return errors.New("judul daftar tidak boleh kosong")
	}
	if strings.TrimSpace(buttonText) == "" {
		return errors.New("teks tombol daftar tidak boleh kosong")
	}
	if len(sections) == 0 {
		return errors.New("single-select membutuhkan minimal satu section")
	}

	sectionJSON := make([]map[string]any, 0, len(sections))
	totalRows := 0
	for _, section := range sections {
		if len(section.Rows) == 0 {
			continue
		}
		rows := make([]map[string]string, 0, len(section.Rows))
		for _, row := range section.Rows {
			rowTitle := strings.TrimSpace(row.Title)
			rowID := strings.TrimSpace(row.ID)
			if rowTitle == "" || rowID == "" {
				return errors.New("setiap baris single-select wajib memiliki title dan ID")
			}
			item := map[string]string{
				"title": rowTitle,
				"id":    rowID,
			}
			if description := strings.TrimSpace(row.Description); description != "" {
				item["description"] = description
			}
			rows = append(rows, item)
			totalRows++
		}
		sectionItem := map[string]any{"rows": rows}
		if sectionTitle := strings.TrimSpace(section.Title); sectionTitle != "" {
			sectionItem["title"] = sectionTitle
		}
		sectionJSON = append(sectionJSON, sectionItem)
	}
	if totalRows == 0 {
		return errors.New("single-select tidak memiliki baris pilihan")
	}
	// WhatsApp clients accept at most 10 selectable rows in a list message.
	// Send larger menus as paginated quick_reply messages instead.
	if totalRows > 10 {
		return fmt.Errorf("single-select maksimal 10 baris, diterima %d; gunakan menu quick-reply bertahap", totalRows)
	}
	if len(sectionJSON) > 10 {
		return fmt.Errorf("single-select maksimal 10 section, diterima %d", len(sectionJSON))
	}

	params := map[string]any{
		"title":      title,
		"buttonText": buttonText,
		"sections":   sectionJSON,
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("encode single-select params: %w", err)
	}

	version := int32(1)
	interactive := &waE2E.InteractiveMessage{
		Header: &waE2E.InteractiveMessage_Header{
			HasMediaAttachment: boolPtr(false),
		},
		Body: &waE2E.InteractiveMessage_Body{
			Text: stringPtr(body),
		},
		InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{
			NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				// HyperMeow derives the biz/native_flow stanza name from the final
				// button. Keep a nameless trailing button so it emits name="mixed";
				// omitting it can make WhatsApp reject single-select with error 405.
				Buttons: []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
					{
						Name:             stringPtr("single_select"),
						ButtonParamsJSON: stringPtr(string(encoded)),
					},
					{}, // required trailing nameless button
				},
				MessageParamsJSON: stringPtr("{}"),
				MessageVersion:    &version,
			},
		},
	}
	if footer := a.footerText(); footer != "" {
		interactive.Footer = &waE2E.InteractiveMessage_Footer{Text: stringPtr(footer)}
	}
	if quoted != nil {
		interactive.ContextInfo = quotedContext(quoted)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	message := &waE2E.Message{
		MessageContextInfo: &waE2E.MessageContextInfo{DeviceListMetadataVersion: proto.Int32(3)},
		InteractiveMessage: interactive,
	}
	resp, err := a.WA.SendMessage(ctx, jid, message)
	if err != nil {
		a.logf("INTERACTIVE", "single-select send failed chat=%s: %v", jid, err)
		return fmt.Errorf("gagal mengirim single-select: %w", err)
	}
	a.logf("INTERACTIVE", "single-select accepted by send API chat=%s messageID=%s sections=%d rows=%d (display/delivery must be verified on recipient)", jid, resp.ID, len(sectionJSON), totalRows)
	return nil
}

// SendListMessage sends a WhatsApp single-select list using the full sections/rows schema.
func (a *App) SendListMessage(ctx context.Context, jid types.JID, body, title, buttonText, footer string, sections []NativeFlowSection, quoted *events.Message) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if strings.TrimSpace(body) == "" || strings.TrimSpace(title) == "" || strings.TrimSpace(buttonText) == "" {
		return errors.New("body, title, dan buttonText wajib diisi")
	}
	if len(sections) == 0 || len(sections) > 10 {
		return errors.New("list membutuhkan 1 sampai 10 sections")
	}
	rows := 0
	for si := range sections {
		if len(sections[si].Rows) == 0 {
			return fmt.Errorf("section %d tidak memiliki rows", si+1)
		}
		for ri := range sections[si].Rows {
			r := &sections[si].Rows[ri]
			r.Title, r.ID, r.Description = strings.TrimSpace(r.Title), strings.TrimSpace(r.ID), strings.TrimSpace(r.Description)
			if r.Title == "" || r.ID == "" {
				return fmt.Errorf("row %d pada section %d harus memiliki title dan id", ri+1, si+1)
			}
			rows++
		}
	}
	if rows > 10 {
		return fmt.Errorf("list maksimal 10 rows, diterima %d", rows)
	}
	interactive := NativeFlowListSectionsMessage(body, footer, sections, title, buttonText)
	if quoted != nil {
		interactive.ContextInfo = quotedContext(quoted)
	}
	msg := &waE2E.Message{MessageContextInfo: &waE2E.MessageContextInfo{DeviceListMetadataVersion: proto.Int32(3)}, InteractiveMessage: interactive}
	if ctx == nil {
		ctx = context.Background()
	}
	resp, err := a.WA.SendMessage(ctx, jid, msg)
	if err != nil {
		a.logf("INTERACTIVE", "list send failed chat=%s: %v", jid, err)
		return err
	}
	a.logf("INTERACTIVE", "list accepted chat=%s id=%s sections=%d rows=%d", jid, resp.ID, len(sections), rows)
	return nil
}

// SendListMessagePaginated sends every section/row to the chat by splitting
// the input into chunks that fit within WhatsApp's 10-sections × 10-rows-per-
// message limit. A trailing "Halaman berikutnya" / "Halaman sebelumnya" row
// is appended to each chunk so the user can navigate by tapping a row whose
// ID is the next-page command (the caller is responsible for routing that
// command back into a re-call of this helper with page+1).
//
// Returns the number of messages actually sent. When sections is empty it
// returns 0 without error.
//
// pageIDPrefix is used to build the navigation row ID; the convention is
// "<prefix> page <N>" where N is the next page number.
func (a *App) SendListMessagePaginated(ctx context.Context, jid types.JID, body, title, buttonText, footer string, sections []NativeFlowSection, pageIDPrefix string, page int) (int, error) {
	if a == nil || a.WA == nil {
		return 0, errors.New("app / WA client nil")
	}
	if len(sections) == 0 {
		return 0, nil
	}
	// Flatten (section, row) pairs while preserving section grouping.
	type item struct {
		section int
		row     NativeFlowRow
	}
	var items []item
	for si, s := range sections {
		for _, r := range s.Rows {
			items = append(items, item{section: si, row: r})
		}
	}
	// 10 rows per page is the WhatsApp hard cap. We reserve one slot for the
	// navigation row, so each page carries 9 data rows.
	const dataRowsPerPage = 9
	totalItems := len(items)
	pages := (totalItems + dataRowsPerPage - 1) / dataRowsPerPage
	if pages == 0 {
		pages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * dataRowsPerPage
	end := start + dataRowsPerPage
	if end > totalItems {
		end = totalItems
	}
	// Re-group the items on this page into sections (max 10 sections/page).
	pageSections := []NativeFlowSection{}
	currentSection := -1
	var current *NativeFlowSection
	for i := start; i < end; i++ {
		it := items[i]
		if it.section != currentSection {
			currentSection = it.section
			s := sections[it.section]
			pageSections = append(pageSections, NativeFlowSection{Title: s.Title})
			current = &pageSections[len(pageSections)-1]
		}
		current.Rows = append(current.Rows, it.row)
	}
	// Append the navigation row as its own section so the user can tap.
	navTitle := fmt.Sprintf("Halaman %d/%d", page, pages)
	navRow := NativeFlowRow{Title: navTitle, ID: pageIDPrefix + " page " + fmt.Sprintf("%d", page)}
	if page > 1 {
		navRow.Title = fmt.Sprintf("← Halaman %d/%d (sebelumnya: %d)", page, pages, page-1)
		navRow.ID = fmt.Sprintf("%s page %d", pageIDPrefix, page-1)
	}
	if page < pages {
		navRow.Title = fmt.Sprintf("Halaman %d/%d (berikutnya: %d) →", page, pages, page+1)
		navRow.ID = fmt.Sprintf("%s page %d", pageIDPrefix, page+1)
	}
	pageSections = append(pageSections, NativeFlowSection{Title: "Navigasi", Rows: []NativeFlowRow{navRow}})
	// Trim to 10 sections if necessary (very unlikely — 9 rows rarely span 10 sections).
	if len(pageSections) > 10 {
		pageSections = pageSections[:10]
	}
	// Trim each section to 10 rows (defensive; should not trigger).
	for i := range pageSections {
		if len(pageSections[i].Rows) > 10 {
			pageSections[i].Rows = pageSections[i].Rows[:10]
		}
	}
	caption := body
	if pages > 1 {
		caption = fmt.Sprintf("%s\n(halaman %d dari %d)", body, page, pages)
	}
	return 1, a.SendListMessage(ctx, jid, caption, title, buttonText, footer, pageSections, nil)
}

// SendInteractive is the generic entry point for supported Native Flow actions.
// For action-specific fields, pass the WhatsApp-native keys in InteractiveButton.Params.
func (a *App) SendInteractive(ctx context.Context, jid types.JID, opts InteractiveMessageOptions) error {
	return a.SendNativeFlow(ctx, jid, opts)
}

type Reply func(string)

func (a *App) React(ctx context.Context, chat types.JID, key *waCommon.MessageKey, emoji string) error {
	if a == nil || a.WA == nil || !a.WA.IsConnected() {
		return errors.New("WhatsApp belum terhubung")
	}
	if key == nil {
		return errors.New("message key tidak boleh nil")
	}
	if strings.TrimSpace(emoji) == "" {
		return errors.New("emoji reaction tidak boleh kosong")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := a.WA.SendMessage(ctx, chat, &waE2E.Message{
		ReactionMessage: &waE2E.ReactionMessage{Key: key, Text: stringPtr(emoji)},
	})
	return err
}

func messageKey(event *events.Message) *waCommon.MessageKey {
	if event == nil {
		return nil
	}
	return &waCommon.MessageKey{
		RemoteJID:   stringPtr(event.Info.Chat.String()),
		ID:          stringPtr(string(event.Info.ID)),
		FromMe:      boolPtr(event.Info.IsFromMe),
		Participant: stringPtr(event.Info.Sender.String()),
	}
}

func (a *App) reactEvent(ctx context.Context, event *events.Message, emoji string) error {
	if event == nil {
		return errors.New("event pesan tidak boleh nil")
	}
	return a.React(ctx, event.Info.Chat, messageKey(event), emoji)
}

func (a *App) replyQuoted(ctx context.Context, event *events.Message) Reply {
	return func(text string) {
		if a == nil || a.WA == nil || !a.WA.IsConnected() || event == nil || strings.TrimSpace(text) == "" {
			return
		}
		if ctx == nil {
			ctx = context.Background()
		}
		content := &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        stringPtr(text),
				ContextInfo: quotedContext(event),
			},
		}
		if _, err := a.WA.SendMessage(ctx, event.Info.Chat, content); err != nil {
			a.logf("SEND", "quoted reply failed: %v", err)
		}
	}
}

// SendQuickReplies sends up to three quick_reply choices.
func (a *App) SendQuickReplies(ctx context.Context, jid types.JID, body, footer string, choices ...struct{ ID, Text string }) error {
	if len(choices) == 0 || len(choices) > 3 {
		return errors.New("quick reply harus berisi 1 sampai 3 pilihan")
	}
	buttons := make([]InteractiveButton, 0, len(choices))
	for _, choice := range choices {
		if strings.TrimSpace(choice.ID) == "" || strings.TrimSpace(choice.Text) == "" {
			return errors.New("quick reply ID dan Text wajib diisi")
		}
		buttons = append(buttons, InteractiveButton{
			Name:   "quick_reply",
			Params: map[string]any{"display_text": choice.Text, "id": choice.ID},
		})
	}
	if err := a.SendNativeFlow(ctx, jid, InteractiveMessageOptions{Body: body, Footer: footer, Buttons: buttons}); err != nil {
		fallback := strings.TrimSpace(body)
		if len(choices) > 0 {
			fallback += "\n\nPILIHAN MANUAL"
			for _, choice := range choices {
				fallback += fmt.Sprintf("\n• %s ketik: %s", strings.TrimSpace(choice.Text), strings.TrimSpace(choice.ID))
			}
		}
		if strings.TrimSpace(footer) != "" {
			fallback += "\n\n" + strings.TrimSpace(footer)
		}
		if fallbackErr := a.SendText(ctx, jid, fallback); fallbackErr != nil {
			return fmt.Errorf("native-flow gagal: %v; fallback teks gagal: %w", err, fallbackErr)
		}
		a.logf("INTERACTIVE", "quick-reply text fallback sent chat=%s; native-flow was rejected: %v", jid, err)
	}
	return nil
}

func (a *App) SendURLButton(ctx context.Context, jid types.JID, body, text, targetURL string) error {
	u, err := url.ParseRequestURI(strings.TrimSpace(targetURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("URL button harus berupa URL http/https yang valid")
	}
	return a.SendNativeFlow(ctx, jid, InteractiveMessageOptions{
		Body: body,
		Buttons: []InteractiveButton{{Name: "cta_url", Params: map[string]any{
			"display_text": text, "url": targetURL,
		}}},
	})
}

func (a *App) SendCallButton(ctx context.Context, jid types.JID, body, text, phone string) error {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return errors.New("nomor telepon wajib diisi")
	}
	return a.SendNativeFlow(ctx, jid, InteractiveMessageOptions{
		Body: body,
		Buttons: []InteractiveButton{{Name: "cta_call", Params: map[string]any{
			"display_text": text, "phone_number": phone,
		}}},
	})
}

// SendNativeFlowAction exposes any supported action (for example form_message,
// inapp_signup, cta_app or catalog_message) with its native parameter object.
func (a *App) SendNativeFlowAction(ctx context.Context, jid types.JID, body, footer, action string, params map[string]any) error {
	action = strings.TrimSpace(action)
	if !webSupportedNativeFlows[action] {
		return fmt.Errorf("native-flow action tidak didukung: %s", action)
	}
	if params == nil {
		params = map[string]any{}
	}
	if _, ok := params["display_text"]; !ok {
		params["display_text"] = "Lanjutkan"
	}
	return a.SendNativeFlow(ctx, jid, InteractiveMessageOptions{
		Body: body, Footer: footer,
		Buttons: []InteractiveButton{{Name: action, Params: params}},
	})
}

func (a *App) SendFormMessage(ctx context.Context, jid types.JID, body, footer string, params map[string]any) error {
	return a.SendNativeFlowAction(ctx, jid, body, footer, "form_message", params)
}

func (a *App) SendInAppSignup(ctx context.Context, jid types.JID, body, footer string, params map[string]any) error {
	return a.SendNativeFlowAction(ctx, jid, body, footer, "inapp_signup", params)
}

func (a *App) SendCopyButton(ctx context.Context, jid types.JID, body, text, copyCode string) error {
	if strings.TrimSpace(copyCode) == "" {
		return errors.New("teks yang akan disalin tidak boleh kosong")
	}
	return a.SendNativeFlow(ctx, jid, InteractiveMessageOptions{
		Body: body,
		Buttons: []InteractiveButton{{Name: "cta_copy", Params: map[string]any{
			"display_text": text, "copy_code": copyCode,
		}}},
	})
}

func parseNativeFlowResponse(raw string) (id, display string, params map[string]any) {
	params = make(map[string]any)
	if strings.TrimSpace(raw) == "" {
		return
	}
	if err := json.Unmarshal([]byte(raw), &params); err != nil {
		params = map[string]any{"_parse_error": err.Error(), "_raw": raw}
		return
	}
	id, _ = params["id"].(string)
	display, _ = params["display_text"].(string)
	if id == "" {
		id, _ = params["button_id"].(string)
	}
	return
}

func (a *App) onInteractiveEvent(evt interface{}) {
	v, ok := evt.(*events.Message)
	if !ok || v == nil || v.Message == nil || v.Info.IsFromMe {
		return
	}
	msg := v.Message
	resp := InteractiveResponse{
		Event: v,
		Chat:  v.Info.Chat, Sender: v.Info.Sender, SenderAlt: v.Info.SenderAlt,
		MessageID: string(v.Info.ID),
	}
	switch {
	case msg.GetInteractiveResponseMessage() != nil:
		native := msg.GetInteractiveResponseMessage().GetNativeFlowResponseMessage()
		if native == nil {
			return
		}
		resp.Kind = "native_flow"
		resp.ButtonName = native.GetName()
		resp.RawJSON = native.GetParamsJSON()
		resp.ButtonID, resp.DisplayText, resp.Params = parseNativeFlowResponse(resp.RawJSON)
	case msg.GetButtonsResponseMessage() != nil:
		button := msg.GetButtonsResponseMessage()
		resp.Kind = "buttons_response"
		resp.ButtonID = button.GetSelectedButtonID()
		resp.DisplayText = button.GetSelectedDisplayText()
	case msg.GetTemplateButtonReplyMessage() != nil:
		button := msg.GetTemplateButtonReplyMessage()
		resp.Kind = "template_button_reply"
		resp.ButtonID = button.GetSelectedID()
		resp.DisplayText = button.GetSelectedDisplayText()
	case msg.GetListResponseMessage() != nil:
		list := msg.GetListResponseMessage()
		resp.Kind = "list_response"
		resp.DisplayText = list.GetTitle()
		if list.GetSingleSelectReply() != nil {
			resp.ButtonID = list.GetSingleSelectReply().GetSelectedRowID()
		}
	default:
		return
	}

	a.logf("INTERACTIVE", "received kind=%s chat=%s sender=%s buttonID=%q display=%q name=%q",
		resp.Kind, resp.Chat, resp.Sender, resp.ButtonID, resp.DisplayText, resp.ButtonName)
	if resp.ButtonID == "" {
		a.logf("INTERACTIVE", "response parsed but has no actionable ID; raw=%q", resp.RawJSON)
	}
	// Callback is an observer/extension hook. Do not let it swallow the
	// built-in command dispatcher; otherwise a parsed button appears to do
	// nothing whenever a callback is configured.
	if a.OnInteractiveResponse != nil {
		a.OnInteractiveResponse(resp)
	}
	if resp.ButtonID != "" {
		a.executeButtonFallback(resp)
	}
}
