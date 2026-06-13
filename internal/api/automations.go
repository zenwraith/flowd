package api

import (
	"net/http"

	"github.com/zenwraith/flowd/internal/domain"
)

type automationsReq struct {
	AutoReplyEnabled bool     `json:"autoReplyEnabled"`
	OrderFlowEnabled bool     `json:"orderFlowEnabled"`
	QnARules         []qnaReq `json:"qnaRules"`
	FallbackReply    string   `json:"fallbackReply"`
}

type qnaReq struct {
	ID        string   `json:"id"`
	Enabled   bool     `json:"enabled"`
	Keywords  []string `json:"keywords"`
	MatchType string   `json:"matchType"`
	ReplyText string   `json:"replyText"`
}

func automationsResponse(c *domain.AutomationConfig) map[string]any {
	rules := make([]map[string]any, 0, len(c.QnARules))
	for _, r := range c.QnARules {
		rules = append(rules, map[string]any{
			"id":        r.ID,
			"enabled":   r.Enabled,
			"keywords":  r.Keywords,
			"matchType": string(r.MatchType),
			"replyText": r.ReplyText,
		})
	}
	return map[string]any{
		"autoReplyEnabled": c.AutoReplyEnabled,
		"orderFlowEnabled": c.OrderFlowEnabled,
		"qnaRules":         rules,
		"fallbackReply":    c.FallbackReply,
	}
}

func (s *Server) getAutomations(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	c, err := s.store.GetAutomationConfig(r.Context(), tid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, automationsResponse(c))
}

func (s *Server) putAutomations(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	var req automationsReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "bad JSON")
		return
	}
	rules := make([]domain.QnARule, 0, len(req.QnARules))
	for _, qr := range req.QnARules {
		mt := domain.MatchContains
		if qr.MatchType == string(domain.MatchExact) {
			mt = domain.MatchExact
		}
		rules = append(rules, domain.QnARule{
			ID:        qr.ID,
			Enabled:   qr.Enabled,
			Keywords:  qr.Keywords,
			MatchType: mt,
			ReplyText: qr.ReplyText,
		})
	}
	cfg := &domain.AutomationConfig{
		TenantID:         tid,
		AutoReplyEnabled: req.AutoReplyEnabled,
		OrderFlowEnabled: req.OrderFlowEnabled,
		QnARules:         rules,
		FallbackReply:    req.FallbackReply,
	}
	if err := s.store.SaveAutomationConfig(r.Context(), cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, automationsResponse(cfg))
}
