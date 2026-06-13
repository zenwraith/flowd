package domain

import "time"

// Direction is a message's direction relative to the business.
type Direction string

const (
	Inbound  Direction = "inbound"
	Outbound Direction = "outbound"
)

// Sender identifies who produced a message.
type Sender string

const (
	SenderCustomer Sender = "customer"
	SenderBot      Sender = "bot"
	SenderAgent    Sender = "agent"
)

// MessageType is the neutral content type of a message.
type MessageType string

const (
	MsgText        MessageType = "text"
	MsgImage       MessageType = "image"
	MsgInteractive MessageType = "interactive"
	MsgTemplate    MessageType = "template"
	MsgOrder       MessageType = "order"
	MsgLocation    MessageType = "location"
	MsgUnknown     MessageType = "unknown"
)

// DeliveryStatus is the delivery state of a message. It only ever moves
// forward (see Outranks); failed is terminal.
type DeliveryStatus string

const (
	StatusQueued    DeliveryStatus = "queued"
	StatusSent      DeliveryStatus = "sent"
	StatusDelivered DeliveryStatus = "delivered"
	StatusRead      DeliveryStatus = "read"
	StatusFailed    DeliveryStatus = "failed"
)

// rank orders the non-terminal statuses. failed is handled separately.
func (s DeliveryStatus) rank() int {
	switch s {
	case StatusQueued:
		return 0
	case StatusSent:
		return 1
	case StatusDelivered:
		return 2
	case StatusRead:
		return 3
	default:
		return -1
	}
}

// Outranks reports whether s represents progress beyond other. It is used to
// drop stale or duplicated status webhooks (architecture §10). A failed status
// always wins; otherwise progress is strictly forward.
func (s DeliveryStatus) Outranks(other DeliveryStatus) bool {
	if other == StatusFailed {
		return false
	}
	if s == StatusFailed {
		return true
	}
	return s.rank() > other.rank()
}

// SystemMessage is flowd's platform-neutral representation of an inbound
// customer message. The auto-reply engine only ever sees this type — never a
// Meta payload. This is the abstraction that keeps the core channel-agnostic.
type SystemMessage struct {
	TenantID       string
	ConversationID string // the customer's wa_id
	MessageID      string // platform message id — the idempotency key
	CustomerWaID   string
	CustomerName   string
	Type           MessageType
	Text           string
	MediaURL       string
	InteractiveID  string // selected button/list id, for interactive replies
	Timestamp      time.Time
}

// SystemEventKind distinguishes the two things a webhook can carry.
type SystemEventKind string

const (
	EventMessage SystemEventKind = "message" // a new inbound customer message
	EventStatus  SystemEventKind = "status"  // a status update for a sent message
)

// SystemEvent is one item extracted from a webhook by the translator. Exactly
// one of Message / Status is set, according to Kind.
type SystemEvent struct {
	Kind          SystemEventKind
	PhoneNumberID string // Meta phone number id — used to route to a tenant
	Message       *SystemMessage
	Status        *StatusUpdate
}

// StatusUpdate is a delivery-status change for a previously sent message.
type StatusUpdate struct {
	MessageID      string
	ConversationID string // recipient wa_id — locates the message document
	Status         DeliveryStatus
	Timestamp      time.Time
	ErrorCode      string
}

// SystemReply is a platform-neutral outbound message produced by the engine.
// The translator converts it into a platform-specific payload before sending.
type SystemReply struct {
	TenantID       string
	ConversationID string
	To             string // customer wa_id
	Sender         Sender
	Type           MessageType
	Text           string
	TemplateName   string   // set when Type == MsgTemplate
	TemplateParams []string // ordered {{1}}, {{2}}, ... substitutions
	Buttons        []ReplyButton
	IdempotencyKey string
}

// ReplyButton is an interactive quick-reply button.
type ReplyButton struct {
	ID    string
	Title string
}
