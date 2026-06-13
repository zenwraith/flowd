package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/idgen"
	"github.com/zenwraith/flowd/internal/ports"
)

func orderResponse(o *domain.Order) map[string]any {
	items := make([]map[string]any, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, map[string]any{
			"productId":      it.ProductID,
			"name":           it.Name,
			"qty":            it.Qty,
			"unitPriceMinor": it.UnitPriceMinor,
		})
	}
	return map[string]any{
		"id":             o.ID,
		"conversationId": o.ConversationID,
		"customerWaId":   o.CustomerWaID,
		"items":          items,
		"totalMinor":     o.TotalMinor,
		"address": map[string]any{
			"line1":    o.Address.Line1,
			"line2":    o.Address.Line2,
			"city":     o.Address.City,
			"state":    o.Address.State,
			"pincode":  o.Address.Pincode,
			"landmark": o.Address.Landmark,
		},
		"paymentMethod": string(o.PaymentMethod),
		"paymentStatus": string(o.PaymentStatus),
		"lifecycle":     string(o.Lifecycle),
		"trackingUrl":   o.TrackingURL,
		"createdAt":     o.CreatedAt.Format(time.RFC3339),
		"updatedAt":     o.UpdatedAt.Format(time.RFC3339),
	}
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	limit, cursor := paginationParams(r)
	lifecycle := r.URL.Query().Get("lifecycle")
	orders, next, err := s.store.ListOrders(r.Context(), tid, lifecycle, limit, cursor)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	items := make([]map[string]any, 0, len(orders))
	for i := range orders {
		items = append(items, orderResponse(&orders[i]))
	}
	out := map[string]any{"orders": items}
	if next == "" {
		out["nextCursor"] = nil
	} else {
		out["nextCursor"] = next
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	oid := r.PathValue("id")
	o, err := s.store.GetOrder(r.Context(), tid, oid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "order_not_found", "No order with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, orderResponse(o))
}

type transitionReq struct {
	To          string `json:"to"`
	TrackingURL string `json:"trackingUrl"`
	Reason      string `json:"reason"`
}

// purposeOf maps an order lifecycle state to the template purpose tag used to
// look up the customer notification for that transition.
var purposeOf = map[domain.OrderLifecycle]string{
	domain.OrderPacked:         "order_packed",
	domain.OrderShipped:        "order_shipped",
	domain.OrderOutForDelivery: "order_out_for_delivery",
	domain.OrderDelivered:      "order_delivered",
	domain.OrderCancelled:      "order_cancelled",
}

// transitionOrder advances an order's lifecycle and fires the matching
// approved template notification to the customer asynchronously.
func (s *Server) transitionOrder(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	oid := r.PathValue("id")

	var req transitionReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "bad JSON")
		return
	}
	to := domain.OrderLifecycle(req.To)

	ctx := r.Context()
	o, err := s.store.GetOrder(ctx, tid, oid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "order_not_found", "No order with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if !o.Lifecycle.CanTransitionTo(to) {
		writeError(w, http.StatusConflict, "invalid_transition",
			"Illegal transition "+string(o.Lifecycle)+" -> "+string(to))
		return
	}
	if to == domain.OrderOutForDelivery && req.TrackingURL == "" {
		writeError(w, http.StatusBadRequest, "invalid_request",
			"trackingUrl is required when transitioning to out_for_delivery")
		return
	}

	uid := ""
	if id := identityFrom(r); id != nil {
		uid = id.UID
	}
	now := s.clock.Now()
	o.Lifecycle = to
	o.LifecycleHistory = append(o.LifecycleHistory, domain.LifecycleEntry{State: to, At: now, ByUID: uid})
	if req.TrackingURL != "" {
		o.TrackingURL = req.TrackingURL
	}
	o.UpdatedAt = now
	if err := s.store.SaveOrder(ctx, o); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	// Fire-and-forget customer notification.
	go s.notifyLifecycle(o.TenantID, o.ID, to)

	writeJSON(w, http.StatusOK, orderResponse(o))
}

// notifyLifecycle looks up the approved template for the given lifecycle
// transition and sends it to the customer. Missing/unapproved templates are
// silently skipped — the dashboard surfaces the gap separately.
func (s *Server) notifyLifecycle(tenantID, orderID string, lc domain.OrderLifecycle) {
	purpose := purposeOf[lc]
	if purpose == "" {
		return
	}
	ctx := context.Background()
	tmpl, err := s.store.TemplateByPurpose(ctx, tenantID, purpose)
	if err != nil {
		log.Printf("notify: no approved template for %s: %v", purpose, err)
		return
	}
	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return
	}
	o, err := s.store.GetOrder(ctx, tenantID, orderID)
	if err != nil {
		return
	}
	custName := ""
	if conv, _ := s.store.GetConversation(ctx, tenantID, o.ConversationID); conv != nil {
		custName = conv.CustomerName
	}

	params := []string{custName, o.ID}
	if lc == domain.OrderOutForDelivery && o.TrackingURL != "" {
		params = append(params, o.TrackingURL)
	}

	reply := domain.SystemReply{
		TenantID:       tenantID,
		ConversationID: o.ConversationID,
		To:             o.CustomerWaID,
		Sender:         domain.SenderBot,
		Type:           domain.MsgTemplate,
		TemplateName:   tmpl.Name,
		TemplateParams: params,
		IdempotencyKey: idgen.NewKey(),
	}
	mid, err := s.messenger.Send(ctx, tenant, reply)
	if err != nil {
		log.Printf("notify: send template %s: %v", tmpl.Name, err)
		return
	}
	now := s.clock.Now()
	out := &domain.Message{
		ID:             mid,
		TenantID:       tenantID,
		ConversationID: o.ConversationID,
		Direction:      domain.Outbound,
		Sender:         domain.SenderBot,
		Type:           domain.MsgTemplate,
		TemplateName:   tmpl.Name,
		Status:         domain.StatusSent,
		IdempotencyKey: reply.IdempotencyKey,
		CreatedAt:      now,
	}
	_ = s.store.UpsertMessage(ctx, out)
}
