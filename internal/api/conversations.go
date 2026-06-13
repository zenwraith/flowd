package api

import (
	"errors"
	"net/http"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/idgen"
	"github.com/zenwraith/flowd/internal/ports"
)

type sendMsgReq struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// sendAgentMessage delivers a free-form agent message. Allowed only inside the
// 24h customer-service window; otherwise responds 409 session_window_closed.
func (s *Server) sendAgentMessage(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	if tid == "" {
		writeError(w, http.StatusForbidden, "no_tenant", "tenant required")
		return
	}
	cid := r.PathValue("cid")

	var req sendMsgReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "bad JSON")
		return
	}
	if req.Type == "" {
		req.Type = "text"
	}
	if req.Type != "text" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Only type=text is supported in V1")
		return
	}
	if req.Text == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Message text is empty")
		return
	}

	ctx := r.Context()
	conv, err := s.store.GetConversation(ctx, tid, cid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "conversation_not_found", "No conversation with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	if !conv.WithinSessionWindow(s.clock.Now()) {
		writeError(w, http.StatusConflict, "session_window_closed",
			"24h customer-service window is closed; use an approved template message")
		return
	}

	tenant, err := s.store.GetTenant(ctx, tid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	reply := domain.SystemReply{
		TenantID:       tid,
		ConversationID: cid,
		To:             conv.CustomerWaID,
		Sender:         domain.SenderAgent,
		Type:           domain.MsgText,
		Text:           req.Text,
		IdempotencyKey: idgen.NewKey(),
	}
	mid, err := s.messenger.Send(ctx, tenant, reply)
	if err != nil {
		writeError(w, http.StatusBadGateway, "send_failed", err.Error())
		return
	}

	now := s.clock.Now()
	out := &domain.Message{
		ID:             mid,
		TenantID:       tid,
		ConversationID: cid,
		Direction:      domain.Outbound,
		Sender:         domain.SenderAgent,
		Type:           domain.MsgText,
		Text:           req.Text,
		Status:         domain.StatusSent,
		IdempotencyKey: reply.IdempotencyKey,
		CreatedAt:      now,
	}
	_ = s.store.UpsertMessage(ctx, out)

	conv.LastMessagePreview = previewText(req.Text)
	conv.LastMessageAt = now
	conv.UpdatedAt = now
	if id := identityFrom(r); id != nil {
		conv.AssignedAgentUID = id.UID
	}
	_ = s.store.SaveConversation(ctx, conv)

	writeJSON(w, http.StatusCreated, map[string]string{
		"messageId": mid,
		"status":    string(domain.StatusSent),
	})
}

func (s *Server) takeoverConversation(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	cid := r.PathValue("cid")
	id := identityFrom(r)
	conv, err := s.store.GetConversation(r.Context(), tid, cid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "conversation_not_found", "not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if id != nil {
		conv.AssignedAgentUID = id.UID
	}
	conv.AutoReplyPaused = true
	conv.UpdatedAt = s.clock.Now()
	if err := s.store.SaveConversation(r.Context(), conv); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"assignedAgentUid": conv.AssignedAgentUID,
		"autoReplyPaused":  conv.AutoReplyPaused,
	})
}

func (s *Server) releaseConversation(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	cid := r.PathValue("cid")
	conv, err := s.store.GetConversation(r.Context(), tid, cid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "conversation_not_found", "not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	conv.AssignedAgentUID = ""
	conv.AutoReplyPaused = false
	conv.UpdatedAt = s.clock.Now()
	if err := s.store.SaveConversation(r.Context(), conv); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"autoReplyPaused": false})
}

func (s *Server) readConversation(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	cid := r.PathValue("cid")
	conv, err := s.store.GetConversation(r.Context(), tid, cid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "conversation_not_found", "not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	conv.UnreadCount = 0
	conv.UpdatedAt = s.clock.Now()
	if err := s.store.SaveConversation(r.Context(), conv); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unreadCount": 0})
}
