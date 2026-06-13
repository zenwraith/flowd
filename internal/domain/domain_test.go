package domain

import (
	"testing"
	"time"
)

func TestDeliveryStatusOutranks(t *testing.T) {
	cases := []struct {
		s, other DeliveryStatus
		want     bool
	}{
		{StatusDelivered, StatusSent, true},
		{StatusSent, StatusDelivered, false},
		{StatusRead, StatusRead, false},
		{StatusFailed, StatusRead, true},
		{StatusRead, StatusFailed, false}, // failed is terminal — nothing outranks it
	}
	for _, c := range cases {
		if got := c.s.Outranks(c.other); got != c.want {
			t.Errorf("%s.Outranks(%s) = %v, want %v", c.s, c.other, got, c.want)
		}
	}
}

func TestMessageApplyStatus(t *testing.T) {
	m := &Message{Status: StatusSent}

	if !m.ApplyStatus(StatusUpdate{Status: StatusDelivered}) {
		t.Fatal("forward status should apply")
	}
	if m.Status != StatusDelivered {
		t.Fatalf("status = %s, want delivered", m.Status)
	}
	if m.ApplyStatus(StatusUpdate{Status: StatusSent}) {
		t.Fatal("stale/duplicate status should be ignored")
	}
	if len(m.StatusHistory) != 1 {
		t.Fatalf("history len = %d, want 1", len(m.StatusHistory))
	}
}

func TestOrderLifecycleTransitions(t *testing.T) {
	if !OrderPlaced.CanTransitionTo(OrderPacked) {
		t.Error("placed -> packed must be allowed")
	}
	if OrderPlaced.CanTransitionTo(OrderShipped) {
		t.Error("placed -> shipped must not skip packed")
	}
	if OrderDelivered.CanTransitionTo(OrderCancelled) {
		t.Error("delivered is terminal")
	}
}

func TestAutomationConfigMatch(t *testing.T) {
	cfg := AutomationConfig{
		QnARules: []QnARule{
			{ID: "r1", Enabled: true, Keywords: []string{"price", "cost"}, MatchType: MatchContains},
			{ID: "r2", Enabled: false, Keywords: []string{"hi"}, MatchType: MatchExact},
		},
	}
	if r := cfg.Match("what is the PRICE?"); r == nil || r.ID != "r1" {
		t.Errorf("expected rule r1 to match, got %v", r)
	}
	if cfg.Match("hi") != nil {
		t.Error("disabled rule must not match")
	}
	if cfg.Match("something unrelated") != nil {
		t.Error("no rule should match")
	}
}

func TestWithinSessionWindow(t *testing.T) {
	now := time.Now()
	if !(Conversation{LastInboundAt: now.Add(-2 * time.Hour)}).WithinSessionWindow(now) {
		t.Error("2h ago must be within the 24h window")
	}
	if (Conversation{LastInboundAt: now.Add(-30 * time.Hour)}).WithinSessionWindow(now) {
		t.Error("30h ago must be outside the window")
	}
	if (Conversation{}).WithinSessionWindow(now) {
		t.Error("a never-messaged conversation is outside the window")
	}
}
