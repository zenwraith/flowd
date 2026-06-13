package meta

import (
	"strconv"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
)

// Translator converts between Meta's wire format and flowd's platform-neutral
// domain types. It is the single boundary where Meta-specific structures touch
// the system — everything inward of here is channel-agnostic (architecture §4).
type Translator struct{}

// Inbound converts a webhook payload into a flat list of system events. Each
// inbound message and each status update becomes one SystemEvent.
func (Translator) Inbound(p WebhookPayload) []domain.SystemEvent {
	var events []domain.SystemEvent

	for _, entry := range p.Entry {
		for _, ch := range entry.Changes {
			v := ch.Value

			// A change carries at most one contact for our single-recipient case.
			contactName := ""
			if len(v.Contacts) > 0 {
				contactName = v.Contacts[0].Profile.Name
			}

			for _, m := range v.Messages {
				events = append(events, domain.SystemEvent{
					Kind:          domain.EventMessage,
					PhoneNumberID: v.Metadata.PhoneNumberID,
					Message: &domain.SystemMessage{
						ConversationID: m.From,
						MessageID:      m.ID,
						CustomerWaID:   m.From,
						CustomerName:   contactName,
						Type:           mapInboundType(m.Type),
						Text:           extractText(m),
						InteractiveID:  extractInteractiveID(m),
						Timestamp:      parseUnix(m.Timestamp),
					},
				})
			}

			for _, s := range v.Statuses {
				events = append(events, domain.SystemEvent{
					Kind:          domain.EventStatus,
					PhoneNumberID: v.Metadata.PhoneNumberID,
					Status: &domain.StatusUpdate{
						MessageID:      s.ID,
						ConversationID: s.RecipientID,
						Status:         mapStatus(s.Status),
						Timestamp:      parseUnix(s.Timestamp),
						ErrorCode:      firstErrorCode(s),
					},
				})
			}
		}
	}
	return events
}

// Outbound converts a neutral reply into a Meta send request.
func (Translator) Outbound(reply domain.SystemReply) SendRequest {
	req := SendRequest{
		MessagingProduct: "whatsapp",
		RecipientType:    "individual",
		To:               reply.To,
	}

	switch {
	case reply.Type == domain.MsgTemplate:
		req.Type = "template"
		t := &SendTemplate{Name: reply.TemplateName}
		t.Language.Code = "en"
		if len(reply.TemplateParams) > 0 {
			comp := TemplateComponent{Type: "body"}
			for _, p := range reply.TemplateParams {
				comp.Parameters = append(comp.Parameters, TemplateParameter{Type: "text", Text: p})
			}
			t.Components = []TemplateComponent{comp}
		}
		req.Template = t

	case len(reply.Buttons) > 0:
		req.Type = "interactive"
		ix := &SendInteractive{Type: "button"}
		ix.Body.Text = reply.Text
		for _, b := range reply.Buttons {
			btn := InteractiveButton{Type: "reply"}
			btn.Reply.ID = b.ID
			btn.Reply.Title = b.Title
			ix.Action.Buttons = append(ix.Action.Buttons, btn)
		}
		req.Interactive = ix

	default:
		req.Type = "text"
		req.Text = &SendText{Body: reply.Text}
	}
	return req
}

func mapInboundType(t string) domain.MessageType {
	switch t {
	case "text":
		return domain.MsgText
	case "image":
		return domain.MsgImage
	case "interactive":
		return domain.MsgInteractive
	case "order":
		return domain.MsgOrder
	case "location":
		return domain.MsgLocation
	default:
		return domain.MsgUnknown
	}
}

func mapStatus(s string) domain.DeliveryStatus {
	switch s {
	case "sent":
		return domain.StatusSent
	case "delivered":
		return domain.StatusDelivered
	case "read":
		return domain.StatusRead
	case "failed":
		return domain.StatusFailed
	default:
		return domain.StatusQueued
	}
}

func extractText(m InboundMsg) string {
	if m.Text != nil {
		return m.Text.Body
	}
	if m.Interactive != nil {
		if m.Interactive.ButtonReply != nil {
			return m.Interactive.ButtonReply.Title
		}
		if m.Interactive.ListReply != nil {
			return m.Interactive.ListReply.Title
		}
	}
	return ""
}

func extractInteractiveID(m InboundMsg) string {
	if m.Interactive == nil {
		return ""
	}
	if m.Interactive.ButtonReply != nil {
		return m.Interactive.ButtonReply.ID
	}
	if m.Interactive.ListReply != nil {
		return m.Interactive.ListReply.ID
	}
	return ""
}

func firstErrorCode(s StatusMsg) string {
	if len(s.Errors) > 0 {
		return strconv.Itoa(s.Errors[0].Code)
	}
	return ""
}

// parseUnix parses a Meta timestamp (Unix seconds as a string). On any error
// it falls back to the current time so a malformed value never drops an event.
func parseUnix(ts string) time.Time {
	secs, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return time.Now().UTC()
	}
	return time.Unix(secs, 0).UTC()
}
