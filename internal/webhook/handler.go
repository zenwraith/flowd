// Package webhook implements the Meta webhook pipeline, layers L0–L4:
// verify signature -> translate -> route to tenant -> persist -> enqueue.
// See docs/01-architecture.md §5.
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/platform/meta"
	"github.com/zenwraith/flowd/internal/ports"
)

// Handler serves the single public webhook endpoint registered with Meta.
type Handler struct {
	verifyToken string
	appSecret   string
	store       ports.Store
	queue       ports.Queue
	clock       ports.Clock
	tr          meta.Translator
}

// NewHandler wires the webhook handler.
func NewHandler(verifyToken, appSecret string, store ports.Store, queue ports.Queue, clock ports.Clock) *Handler {
	return &Handler{
		verifyToken: verifyToken,
		appSecret:   appSecret,
		store:       store,
		queue:       queue,
		clock:       clock,
	}
}

// ServeHTTP routes the GET verification handshake and POST event delivery.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.verify(w, r)
	case http.MethodPost:
		h.receive(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// verify answers Meta's GET subscription handshake by echoing hub.challenge.
func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("hub.mode") == "subscribe" && q.Get("hub.verify_token") == h.verifyToken {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(q.Get("hub.challenge")))
		return
	}
	http.Error(w, "verification failed", http.StatusForbidden)
}

// receive runs the inbound pipeline and acknowledges Meta quickly (PRD NFR-1).
func (h *Handler) receive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "cannot read body", http.StatusBadRequest)
		return
	}

	// L0 — verify the Meta signature over the raw body.
	if !h.validSignature(r.Header.Get("X-Hub-Signature-256"), body) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	var payload meta.WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		// A payload we can never parse: ACK 200 so Meta stops retrying it.
		log.Printf("webhook: unparseable payload: %v", err)
		w.WriteHeader(http.StatusOK)
		return
	}

	// L1 — translate the Meta payload into neutral system events.
	events := h.tr.Inbound(payload)

	// L2–L4 — route, persist, enqueue. One bad event never fails the batch.
	for _, ev := range events {
		if err := h.process(r.Context(), ev); err != nil {
			log.Printf("webhook: process event: %v", err)
		}
	}

	w.WriteHeader(http.StatusOK)
}

// process handles a single event: route to its tenant, then persist/enqueue.
func (h *Handler) process(ctx context.Context, ev domain.SystemEvent) error {
	// L2 — route phone_number_id -> tenant.
	tenant, err := h.store.TenantByPhoneNumberID(ctx, ev.PhoneNumberID)
	if err != nil {
		return fmt.Errorf("route phone %q: %w", ev.PhoneNumberID, err)
	}

	switch ev.Kind {
	case domain.EventMessage:
		return h.handleMessage(ctx, tenant, ev.Message)
	case domain.EventStatus:
		// Status updates only mutate the stored message — never enqueued.
		return h.store.UpdateMessageStatus(ctx, tenant.ID, *ev.Status)
	default:
		return nil
	}
}

func (h *Handler) handleMessage(ctx context.Context, tenant *domain.Tenant, sm *domain.SystemMessage) error {
	sm.TenantID = tenant.ID
	now := h.clock.Now()

	// L3 — persist the inbound message (idempotent on MessageID).
	msg := &domain.Message{
		ID:             sm.MessageID,
		TenantID:       tenant.ID,
		ConversationID: sm.ConversationID,
		Direction:      domain.Inbound,
		Sender:         domain.SenderCustomer,
		Type:           sm.Type,
		Text:           sm.Text,
		MediaURL:       sm.MediaURL,
		Status:         domain.StatusDelivered,
		CreatedAt:      sm.Timestamp,
	}
	if err := h.store.UpsertMessage(ctx, msg); err != nil {
		return fmt.Errorf("persist message: %w", err)
	}

	// L3 — refresh conversation metadata (preview, session window, unread).
	if err := h.touchConversation(ctx, tenant.ID, sm, now); err != nil {
		return fmt.Errorf("update conversation: %w", err)
	}

	// L4 — enqueue for the auto-reply worker (L5–L7 run downstream).
	if err := h.queue.PublishInbound(ctx, *sm); err != nil {
		return fmt.Errorf("enqueue message: %w", err)
	}
	return nil
}

// touchConversation creates or updates the conversation document for an
// inbound message.
func (h *Handler) touchConversation(ctx context.Context, tenantID string, sm *domain.SystemMessage, now time.Time) error {
	conv, err := h.store.GetConversation(ctx, tenantID, sm.ConversationID)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		conv = &domain.Conversation{
			ID:           sm.ConversationID,
			TenantID:     tenantID,
			CustomerWaID: sm.CustomerWaID,
			FlowState:    domain.FlowIdle,
			FlowContext:  map[string]any{},
			CreatedAt:    now,
		}
	case err != nil:
		return err
	}

	if sm.CustomerName != "" {
		conv.CustomerName = sm.CustomerName
	}
	conv.LastMessagePreview = preview(sm.Text)
	conv.LastMessageAt = sm.Timestamp
	conv.LastInboundAt = sm.Timestamp
	conv.UnreadCount++
	conv.UpdatedAt = now
	return h.store.SaveConversation(ctx, conv)
}

// validSignature verifies Meta's X-Hub-Signature-256 header — HMAC-SHA256 of
// the raw request body keyed by the app secret. An unset secret disables the
// check; that is acceptable for local development only (PRD NFR-8).
func (h *Handler) validSignature(header string, body []byte) bool {
	if h.appSecret == "" {
		log.Println("webhook: WARNING signature verification disabled (META_APP_SECRET unset)")
		return true
	}
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(h.appSecret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.TrimPrefix(header, prefix)))
}

func preview(s string) string {
	const max = 80
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		return string([]rune(s)[:max]) + "…"
	}
	return s
}
