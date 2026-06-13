package domain

import "time"

// sessionWindow is the WhatsApp 24-hour customer-service window. Free-form
// messages are only allowed within it; see docs/00-PRD.md C-1.
const sessionWindow = 24 * time.Hour

// FlowState is the state of the guided order flow for a conversation.
// See the state machine in docs/01-architecture.md §8.
type FlowState string

const (
	FlowIdle            FlowState = "idle"
	FlowCollectingItems FlowState = "collecting_items"
	FlowAwaitingAddress FlowState = "awaiting_address"
	FlowAwaitingPayment FlowState = "awaiting_payment"
	FlowOrderPlaced     FlowState = "order_placed"
)

// Conversation is the running thread between a tenant and one customer.
// Its id is the customer's wa_id. It also carries the order-flow state so the
// flow survives across messages and service restarts.
type Conversation struct {
	ID                 string
	TenantID           string
	CustomerWaID       string
	CustomerName       string
	LastMessagePreview string
	LastMessageAt      time.Time
	LastInboundAt      time.Time
	UnreadCount        int
	FlowState          FlowState
	FlowContext        map[string]any // scratch data for the active flow
	AssignedAgentUID   string            // set when a human takes over
	AutoReplyPaused    bool              // true while an agent is handling it
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// WithinSessionWindow reports whether a free-form message may be sent now.
// Outside the window, only approved template messages are permitted.
func (c Conversation) WithinSessionWindow(now time.Time) bool {
	return !c.LastInboundAt.IsZero() && now.Sub(c.LastInboundAt) <= sessionWindow
}

// BotHandles reports whether the auto-reply engine should respond. A
// conversation an agent has taken over is left to the agent.
func (c Conversation) BotHandles() bool {
	return !c.AutoReplyPaused && c.AssignedAgentUID == ""
}

// Message is a persisted message, inbound or outbound. Its id is the platform
// message id, which makes UpsertMessage idempotent (architecture §10).
type Message struct {
	ID             string
	TenantID       string
	ConversationID string
	Direction      Direction
	Sender         Sender
	Type           MessageType
	Text           string
	MediaURL       string
	TemplateName   string
	Status         DeliveryStatus
	StatusHistory  []StatusEntry
	ErrorCode      string
	IdempotencyKey string
	CreatedAt      time.Time
}

// StatusEntry is one observed delivery-status transition.
type StatusEntry struct {
	Status DeliveryStatus
	At     time.Time
}

// ApplyStatus advances the message status if u represents forward progress,
// and returns whether a change was made. Stale/duplicate updates are ignored.
func (m *Message) ApplyStatus(u StatusUpdate) bool {
	if !u.Status.Outranks(m.Status) {
		return false
	}
	m.Status = u.Status
	if u.ErrorCode != "" {
		m.ErrorCode = u.ErrorCode
	}
	m.StatusHistory = append(m.StatusHistory, StatusEntry{Status: u.Status, At: u.Timestamp})
	return true
}
