package autoreply

import (
	"testing"

	"github.com/zenwraith/flowd/internal/domain"
)

// TestAdvanceFlowHappyPath walks the guided order flow end to end.
func TestAdvanceFlowHappyPath(t *testing.T) {
	conv := &domain.Conversation{FlowState: domain.FlowIdle}

	reply := AdvanceFlow(conv, domain.SystemMessage{Text: "I want to order"})
	if conv.FlowState != domain.FlowCollectingItems {
		t.Fatalf("after intent: state = %s, want collecting_items", conv.FlowState)
	}
	if reply.Text == "" {
		t.Error("expected a prompt to start collecting items")
	}

	reply = AdvanceFlow(conv, domain.SystemMessage{Text: "Cotton Kurta"})
	if conv.FlowState != domain.FlowCollectingItems {
		t.Fatalf("after item: state = %s, want collecting_items", conv.FlowState)
	}
	items, _ := conv.FlowContext["items"].([]any)
	if len(items) != 1 {
		t.Errorf("items = %v, want 1 entry", items)
	}

	_ = AdvanceFlow(conv, domain.SystemMessage{Text: "done"})
	if conv.FlowState != domain.FlowAwaitingAddress {
		t.Fatalf("after done: state = %s, want awaiting_address", conv.FlowState)
	}

	_ = AdvanceFlow(conv, domain.SystemMessage{Text: "12 MG Road, Pune 411001"})
	if conv.FlowState != domain.FlowAwaitingPayment {
		t.Fatalf("after address: state = %s, want awaiting_payment", conv.FlowState)
	}
	if conv.FlowContext["address"] != "12 MG Road, Pune 411001" {
		t.Error("address not captured")
	}

	reply = AdvanceFlow(conv, domain.SystemMessage{InteractiveID: "pay_cod"})
	if conv.FlowState != domain.FlowOrderPlaced {
		t.Fatalf("after payment: state = %s, want order_placed", conv.FlowState)
	}
	if reply.Text == "" {
		t.Error("expected an order-confirmation reply")
	}
	if conv.FlowContext["payment"] != "pay_cod" {
		t.Error("payment not captured")
	}
}

func TestIsOrderIntent(t *testing.T) {
	if !isOrderIntent("I'd like to BUY this") {
		t.Error(`"buy" should be detected as order intent`)
	}
	if !isOrderIntent("can I order 2 of these") {
		t.Error(`"order" should be detected as order intent`)
	}
	if isOrderIntent("just saying hello") {
		t.Error("a greeting is not order intent")
	}
}
