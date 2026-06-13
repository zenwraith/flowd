// Package autoreply implements pipeline layers L5–L7 (docs/01-architecture.md
// §5): the auto-reply engine, the QnA rules, and the guided order-flow state
// machine. It is platform-agnostic — it operates only on domain types.
package autoreply

import (
	"context"
	"fmt"
	"log"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Engine decides on and delivers an auto-reply for an inbound message.
type Engine struct {
	store     ports.AdminStore
	messenger ports.Messenger
	clock     ports.Clock
}

// NewEngine wires the auto-reply engine.
func NewEngine(store ports.AdminStore, messenger ports.Messenger, clock ports.Clock) *Engine {
	return &Engine{store: store, messenger: messenger, clock: clock}
}

// Handle processes one inbound message: load context (L5), decide on a reply,
// translate + deliver (L6–L7), persist the outbound message, and — if the order
// flow just completed — persist the resulting Order.
func (e *Engine) Handle(ctx context.Context, msg domain.SystemMessage) error {
	tenant, err := e.store.GetTenant(ctx, msg.TenantID)
	if err != nil {
		return fmt.Errorf("autoreply: load tenant: %w", err)
	}

	conv, err := e.store.GetConversation(ctx, msg.TenantID, msg.ConversationID)
	if err != nil {
		return fmt.Errorf("autoreply: load conversation: %w", err)
	}

	if !conv.BotHandles() {
		return nil
	}

	cfg, err := e.store.GetAutomationConfig(ctx, msg.TenantID)
	if err != nil {
		return fmt.Errorf("autoreply: load automation config: %w", err)
	}
	if !cfg.AutoReplyEnabled {
		return nil
	}

	prevFlow := conv.FlowState
	reply, ok := e.decide(conv, cfg, msg)
	if !ok {
		// Persist any conversation state changes still (the state machine may
		// have transitioned to idle without producing a reply).
		conv.UpdatedAt = e.clock.Now()
		_ = e.store.SaveConversation(ctx, conv)
		return nil
	}

	// L6–L7 — deliver. The Messenger adapter translates the neutral reply.
	messageID, err := e.messenger.Send(ctx, tenant, reply)
	if err != nil {
		return fmt.Errorf("autoreply: send: %w", err)
	}

	// L7 — persist the outbound message.
	out := &domain.Message{
		ID:             messageID,
		TenantID:       conv.TenantID,
		ConversationID: conv.ID,
		Direction:      domain.Outbound,
		Sender:         reply.Sender,
		Type:           reply.Type,
		Text:           reply.Text,
		TemplateName:   reply.TemplateName,
		Status:         domain.StatusSent,
		IdempotencyKey: reply.IdempotencyKey,
		CreatedAt:      e.clock.Now(),
	}
	if err := e.store.UpsertMessage(ctx, out); err != nil {
		return fmt.Errorf("autoreply: persist outbound: %w", err)
	}

	// Order placement: if the customer just confirmed payment, persist the order.
	if prevFlow == domain.FlowAwaitingPayment && conv.FlowState == domain.FlowOrderPlaced {
		if err := e.createOrderFromFlow(ctx, conv); err != nil {
			// Order persistence failing must not abort the reply send (already done).
			log.Printf("autoreply: create order: %v", err)
		}
	}

	conv.UpdatedAt = e.clock.Now()
	return e.store.SaveConversation(ctx, conv)
}

// decide chooses a reply. Priority: active order flow > order intent > QnA > fallback.
// May mutate conv.FlowState / conv.FlowContext.
func (e *Engine) decide(conv *domain.Conversation, cfg *domain.AutomationConfig, msg domain.SystemMessage) (domain.SystemReply, bool) {
	if cfg.OrderFlowEnabled && conv.FlowState != domain.FlowIdle {
		reply := AdvanceFlow(conv, msg)
		if !isEmptyReply(reply) {
			return e.address(conv, reply), true
		}
		// flow ended with nothing to say — fall through
	}
	if cfg.OrderFlowEnabled && conv.FlowState == domain.FlowIdle && isOrderIntent(msg.Text) {
		reply := AdvanceFlow(conv, msg)
		return e.address(conv, reply), true
	}
	if rule := cfg.Match(msg.Text); rule != nil {
		return e.text(conv, rule.ReplyText), true
	}
	if cfg.FallbackReply != "" {
		return e.text(conv, cfg.FallbackReply), true
	}
	return domain.SystemReply{}, false
}

func (e *Engine) text(conv *domain.Conversation, body string) domain.SystemReply {
	return domain.SystemReply{
		TenantID:       conv.TenantID,
		ConversationID: conv.ID,
		To:             conv.CustomerWaID,
		Sender:         domain.SenderBot,
		Type:           domain.MsgText,
		Text:           body,
		IdempotencyKey: newKey(),
	}
}

// address fills the routing fields on a reply produced by the state machine.
func (e *Engine) address(conv *domain.Conversation, reply domain.SystemReply) domain.SystemReply {
	reply.TenantID = conv.TenantID
	reply.ConversationID = conv.ID
	reply.To = conv.CustomerWaID
	reply.Sender = domain.SenderBot
	if reply.IdempotencyKey == "" {
		reply.IdempotencyKey = newKey()
	}
	return reply
}

func isEmptyReply(r domain.SystemReply) bool {
	return r.Text == "" && len(r.Buttons) == 0 && r.TemplateName == ""
}

// createOrderFromFlow builds and persists an Order from the conversation's
// FlowContext (items, address, payment). Items are captured as text in V1; a
// later roadmap task wires catalogue matching to attach productId + price.
func (e *Engine) createOrderFromFlow(ctx context.Context, conv *domain.Conversation) error {
	itemsRaw, _ := conv.FlowContext["items"].([]any)
	items := make([]domain.OrderItem, 0, len(itemsRaw))
	for _, it := range itemsRaw {
		if s, ok := it.(string); ok {
			items = append(items, domain.OrderItem{Name: s, Qty: 1})
		}
	}
	address, _ := conv.FlowContext["address"].(string)
	payment, _ := conv.FlowContext["payment"].(string)
	method := domain.PaymentCOD
	if payment == "pay_online" {
		method = domain.PaymentOnline
	}

	now := e.clock.Now()
	o := &domain.Order{
		ID:             newID("ord"),
		TenantID:       conv.TenantID,
		ConversationID: conv.ID,
		CustomerWaID:   conv.CustomerWaID,
		Items:          items,
		Address:        domain.Address{Line1: address},
		PaymentMethod:  method,
		PaymentStatus:  domain.PayPending,
		Lifecycle:      domain.OrderPlaced,
		LifecycleHistory: []domain.LifecycleEntry{
			{State: domain.OrderPlaced, At: now, ByUID: "bot"},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	o.TotalMinor = o.ComputeTotalMinor() // 0 until pricing is wired
	return e.store.SaveOrder(ctx, o)
}
