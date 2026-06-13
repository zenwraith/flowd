package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zenwraith/flowd/internal/auth"
	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/platform/meta"
	"github.com/zenwraith/flowd/internal/ports"
	"github.com/zenwraith/flowd/internal/store/memory"
)

// --- test doubles ---

type fakeMessenger struct{ last domain.SystemReply }

func (f *fakeMessenger) Send(_ context.Context, _ *domain.Tenant, r domain.SystemReply) (string, error) {
	f.last = r
	return "msg_fake_id", nil
}

type fakeCatalog struct{}

func (fakeCatalog) UpsertItem(context.Context, *domain.Tenant, *domain.Product) (string, error) {
	return "meta_fake_item", nil
}
func (fakeCatalog) DeleteItem(context.Context, *domain.Tenant, string) error { return nil }

type fakeMedia struct{}

func (fakeMedia) Upload(_ context.Context, _, _, _ string, _ io.Reader) (string, error) {
	return "https://storage.googleapis.com/fake/x.jpg", nil
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

// newTestServer wires a Server with an in-memory store pre-seeded with one
// tenant, an owner user (u_owner), and an agent user (u_agent).
func newTestServer(t *testing.T) (*Server, ports.AdminStore) {
	t.Helper()
	store := memory.New()
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()

	tenant := &domain.Tenant{
		ID:     "tnt_t1",
		Status: domain.TenantActive,
		WABA: domain.WABA{
			PhoneNumberID:      "phone1",
			DisplayPhoneNumber: "+91...",
			AccessToken:        "token",
		},
		CreatedAt: now,
	}
	_ = store.SaveTenant(ctx, tenant)
	_ = store.SaveUserMapping(ctx, &domain.UserMapping{FirebaseUID: "u_owner", TenantID: "tnt_t1", Role: domain.RoleOwner})
	_ = store.SaveUserMapping(ctx, &domain.UserMapping{FirebaseUID: "u_agent", TenantID: "tnt_t1", Role: domain.RoleAgent})

	server := NewServer(
		store,
		&fakeMessenger{},
		fakeCatalog{},
		fakeMedia{},
		auth.DevVerifier{},
		fixedClock{now: now},
		meta.NewClient("http://meta.test", "v21.0"),
		Config{},
	)
	return server, store
}

func do(s *Server, method, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	return w
}

// --- tests ---

func TestHealth(t *testing.T) {
	s, _ := newTestServer(t)
	w := do(s, "GET", "/v1/health", "", "")
	if w.Code != 200 {
		t.Fatalf("code = %d", w.Code)
	}
}

func TestRequireAuth(t *testing.T) {
	s, _ := newTestServer(t)
	w := do(s, "GET", "/v1/products", "", "")
	if w.Code != 401 {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestCreateProductOwnerAllowed(t *testing.T) {
	s, store := newTestServer(t)
	body := `{"name":"Kurta","currency":"INR","priceMinor":149900,"stock":10}`
	w := do(s, "POST", "/v1/products", body, "dev:u_owner:o@x.com")
	if w.Code != 201 {
		t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	id, _ := resp["id"].(string)
	if id == "" {
		t.Fatal("response missing product id")
	}
	p, err := store.GetProduct(context.Background(), "tnt_t1", id)
	if err != nil {
		t.Fatalf("product not persisted: %v", err)
	}
	if p.Name != "Kurta" || p.PriceMinor != 149900 {
		t.Errorf("unexpected product %+v", p)
	}
}

func TestCreateProductAgentForbidden(t *testing.T) {
	s, _ := newTestServer(t)
	body := `{"name":"x","currency":"INR"}`
	w := do(s, "POST", "/v1/products", body, "dev:u_agent")
	if w.Code != 403 {
		t.Fatalf("expected 403 for agent, got %d", w.Code)
	}
}

func TestSessionWindowClosed(t *testing.T) {
	s, store := newTestServer(t)
	cid := "919876543210"
	conv := &domain.Conversation{
		ID: cid, TenantID: "tnt_t1", CustomerWaID: cid,
		LastInboundAt: time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC), // > 24h before fixedClock.now
	}
	_ = store.SaveConversation(context.Background(), conv)
	body := `{"type":"text","text":"hi"}`
	w := do(s, "POST", "/v1/conversations/"+cid+"/messages", body, "dev:u_agent")
	if w.Code != 409 {
		t.Fatalf("expected 409 session_window_closed, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestSessionWindowOpen(t *testing.T) {
	s, store := newTestServer(t)
	cid := "919876543210"
	conv := &domain.Conversation{
		ID: cid, TenantID: "tnt_t1", CustomerWaID: cid,
		LastInboundAt: time.Date(2026, 5, 22, 11, 0, 0, 0, time.UTC), // 1h before fixedClock.now
	}
	_ = store.SaveConversation(context.Background(), conv)
	body := `{"type":"text","text":"hi"}`
	w := do(s, "POST", "/v1/conversations/"+cid+"/messages", body, "dev:u_agent")
	if w.Code != 201 {
		t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestOrderTransitionInvalid(t *testing.T) {
	s, store := newTestServer(t)
	_ = store.SaveOrder(context.Background(), &domain.Order{
		ID: "ord_1", TenantID: "tnt_t1", Lifecycle: domain.OrderPlaced,
	})
	w := do(s, "POST", "/v1/orders/ord_1/transition", `{"to":"shipped"}`, "dev:u_agent")
	if w.Code != 409 {
		t.Fatalf("expected 409 invalid_transition, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestOrderTransitionValid(t *testing.T) {
	s, store := newTestServer(t)
	_ = store.SaveOrder(context.Background(), &domain.Order{
		ID: "ord_2", TenantID: "tnt_t1", Lifecycle: domain.OrderPlaced,
	})
	w := do(s, "POST", "/v1/orders/ord_2/transition", `{"to":"packed"}`, "dev:u_agent")
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	o, _ := store.GetOrder(context.Background(), "tnt_t1", "ord_2")
	if o.Lifecycle != domain.OrderPacked {
		t.Errorf("lifecycle = %s, want packed", o.Lifecycle)
	}
}

func TestOrderTransitionOutForDeliveryRequiresTracking(t *testing.T) {
	s, store := newTestServer(t)
	_ = store.SaveOrder(context.Background(), &domain.Order{
		ID: "ord_3", TenantID: "tnt_t1", Lifecycle: domain.OrderShipped,
	})
	w := do(s, "POST", "/v1/orders/ord_3/transition", `{"to":"out_for_delivery"}`, "dev:u_agent")
	if w.Code != 400 {
		t.Fatalf("expected 400 (trackingUrl required), got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAutomationsRoundTrip(t *testing.T) {
	s, _ := newTestServer(t)
	put := `{"autoReplyEnabled":true,"orderFlowEnabled":false,
	         "qnaRules":[{"id":"r1","enabled":true,"keywords":["price"],"matchType":"contains","replyText":"see catalogue"}],
	         "fallbackReply":"please wait"}`
	w := do(s, "PUT", "/v1/automations", put, "dev:u_owner")
	if w.Code != 200 {
		t.Fatalf("PUT /automations: code=%d body=%s", w.Code, w.Body.String())
	}
	w = do(s, "GET", "/v1/automations", "", "dev:u_owner")
	if w.Code != 200 {
		t.Fatalf("GET /automations: code=%d", w.Code)
	}
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got["fallbackReply"] != "please wait" {
		t.Errorf("fallbackReply = %v", got["fallbackReply"])
	}
}
