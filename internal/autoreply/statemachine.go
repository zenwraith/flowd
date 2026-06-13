package autoreply

import (
	"strings"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/idgen"
)

// AdvanceFlow is the guided order-flow state machine (docs/01-architecture.md
// §8). It reads conv.FlowState, mutates conv.FlowState and conv.FlowContext,
// and returns the bot reply (without routing fields — engine.address fills
// those in). No I/O — trivially unit-testable.
func AdvanceFlow(conv *domain.Conversation, msg domain.SystemMessage) domain.SystemReply {
	if conv.FlowContext == nil {
		conv.FlowContext = map[string]any{}
	}

	switch conv.FlowState {
	case domain.FlowIdle:
		conv.FlowState = domain.FlowCollectingItems
		conv.FlowContext["items"] = []any{}
		return prompt("Great! 🛍️ Tell me which item(s) you'd like to order. " +
			"Reply *done* once you've added everything.")

	case domain.FlowCollectingItems:
		if isDone(msg.Text) {
			conv.FlowState = domain.FlowAwaitingAddress
			return prompt("Please share your full delivery address — house/flat, " +
				"street, city, and pincode.")
		}
		// TODO(roadmap 4.2): match msg.Text against the catalogue and add the
		// chosen product to the draft cart with price and id.
		items, _ := conv.FlowContext["items"].([]any)
		items = append(items, msg.Text)
		conv.FlowContext["items"] = items
		return prompt("Added ✅  Add another item, or reply *done* to continue.")

	case domain.FlowAwaitingAddress:
		// TODO(roadmap 4.2): structured address parsing.
		conv.FlowContext["address"] = msg.Text
		conv.FlowState = domain.FlowAwaitingPayment
		return paymentPrompt()

	case domain.FlowAwaitingPayment:
		pay := msg.InteractiveID
		if pay == "" {
			lower := strings.ToLower(msg.Text)
			switch {
			case strings.Contains(lower, "online") || strings.Contains(lower, "pay online"):
				pay = "pay_online"
			default:
				pay = "pay_cod" // default to COD if customer's intent is unclear
			}
		}
		conv.FlowContext["payment"] = pay
		conv.FlowState = domain.FlowOrderPlaced
		return prompt("Your order is confirmed! 🎉 We'll keep you posted at every step.")

	case domain.FlowOrderPlaced:
		// Flow complete: hand the next turn back to QnA.
		conv.FlowState = domain.FlowIdle
		conv.FlowContext = map[string]any{}
		return domain.SystemReply{}
	}
	return domain.SystemReply{}
}

func prompt(text string) domain.SystemReply {
	return domain.SystemReply{Type: domain.MsgText, Text: text}
}

func paymentPrompt() domain.SystemReply {
	return domain.SystemReply{
		Type: domain.MsgInteractive,
		Text: "How would you like to pay?",
		Buttons: []domain.ReplyButton{
			{ID: "pay_cod", Title: "Cash on Delivery"},
			{ID: "pay_online", Title: "Pay Online"},
		},
	}
}

func isDone(text string) bool {
	return strings.EqualFold(strings.TrimSpace(text), "done")
}

var orderIntentWords = []string{"order", "buy", "purchase"}

func isOrderIntent(text string) bool {
	lower := strings.ToLower(text)
	for _, w := range orderIntentWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// newKey is a small alias kept so engine.go reads naturally.
func newKey() string         { return idgen.NewKey() }
func newID(prefix string) string { return idgen.New(prefix) }
