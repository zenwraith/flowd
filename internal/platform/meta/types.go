// Package meta is the WhatsApp / Meta Cloud API adapter. It owns every
// Meta-specific wire type; the rest of flowd never imports these. The
// Translator converts between this package's types and domain's neutral types
// (docs/01-architecture.md §4).
package meta

// --- Inbound webhook payload (Meta -> flowd) ---

// WebhookPayload is the root object of a WhatsApp Cloud API webhook POST.
type WebhookPayload struct {
	Object string         `json:"object"`
	Entry  []WebhookEntry `json:"entry"`
}

// WebhookEntry is one WABA's batch of changes.
type WebhookEntry struct {
	ID      string          `json:"id"`
	Changes []WebhookChange `json:"changes"`
}

// WebhookChange wraps a single change (the "messages" field for our purposes).
type WebhookChange struct {
	Field string       `json:"field"`
	Value WebhookValue `json:"value"`
}

// WebhookValue carries the contacts, messages, and statuses of a change.
type WebhookValue struct {
	MessagingProduct string       `json:"messaging_product"`
	Metadata         Metadata     `json:"metadata"`
	Contacts         []Contact    `json:"contacts"`
	Messages         []InboundMsg `json:"messages"`
	Statuses         []StatusMsg  `json:"statuses"`
}

// Metadata identifies which business phone number received the event. Its
// PhoneNumberID is how flowd routes the event to a tenant.
type Metadata struct {
	DisplayPhoneNumber string `json:"display_phone_number"`
	PhoneNumberID      string `json:"phone_number_id"`
}

// Contact is the customer profile attached to inbound messages.
type Contact struct {
	WaID    string `json:"wa_id"`
	Profile struct {
		Name string `json:"name"`
	} `json:"profile"`
}

// InboundMsg is a single customer message in a webhook.
type InboundMsg struct {
	From      string `json:"from"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"` // Unix seconds, as a string
	Type      string `json:"type"`

	Text *struct {
		Body string `json:"body"`
	} `json:"text"`

	Image *struct {
		ID       string `json:"id"`
		MimeType string `json:"mime_type"`
	} `json:"image"`

	Interactive *struct {
		Type        string `json:"type"`
		ButtonReply *struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"button_reply"`
		ListReply *struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"list_reply"`
	} `json:"interactive"`

	Location *struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"location"`
}

// StatusMsg is a delivery-status update for a message flowd previously sent.
type StatusMsg struct {
	ID          string `json:"id"`
	Status      string `json:"status"` // sent | delivered | read | failed
	Timestamp   string `json:"timestamp"`
	RecipientID string `json:"recipient_id"`
	Errors      []struct {
		Code  int    `json:"code"`
		Title string `json:"title"`
	} `json:"errors"`
}

// --- Outbound send request (flowd -> Meta) ---

// SendRequest is the body of a POST /{phone-number-id}/messages call.
type SendRequest struct {
	MessagingProduct string           `json:"messaging_product"`
	RecipientType    string           `json:"recipient_type"`
	To               string           `json:"to"`
	Type             string           `json:"type"`
	Text             *SendText        `json:"text,omitempty"`
	Interactive      *SendInteractive `json:"interactive,omitempty"`
	Template         *SendTemplate    `json:"template,omitempty"`
}

// SendText is a plain text message body.
type SendText struct {
	Body string `json:"body"`
}

// SendInteractive is a reply-buttons message.
type SendInteractive struct {
	Type   string `json:"type"` // "button"
	Body   struct {
		Text string `json:"text"`
	} `json:"body"`
	Action struct {
		Buttons []InteractiveButton `json:"buttons"`
	} `json:"action"`
}

// InteractiveButton is one quick-reply button.
type InteractiveButton struct {
	Type  string `json:"type"` // "reply"
	Reply struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"reply"`
}

// SendTemplate is a template message body.
type SendTemplate struct {
	Name     string `json:"name"`
	Language struct {
		Code string `json:"code"`
	} `json:"language"`
	Components []TemplateComponent `json:"components,omitempty"`
}

// TemplateComponent is one component (header/body) of a template send.
type TemplateComponent struct {
	Type       string              `json:"type"`
	Parameters []TemplateParameter `json:"parameters"`
}

// TemplateParameter is one {{n}} substitution value.
type TemplateParameter struct {
	Type string `json:"type"` // "text"
	Text string `json:"text"`
}

// SendResponse is the reply to a successful send.
type SendResponse struct {
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
}
