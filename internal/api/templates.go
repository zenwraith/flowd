package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/idgen"
	"github.com/zenwraith/flowd/internal/ports"
)

type templateReq struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Language string `json:"language"`
	BodyText string `json:"bodyText"`
	Purpose  string `json:"purpose"`
}

func templateResponse(t *domain.Template) map[string]any {
	return map[string]any{
		"id":             t.ID,
		"name":           t.Name,
		"category":       string(t.Category),
		"language":       t.Language,
		"bodyText":       t.BodyText,
		"purpose":        t.Purpose,
		"metaTemplateId": t.MetaTemplateID,
		"approvalStatus": string(t.ApprovalStatus),
		"createdAt":      t.CreatedAt.Format(time.RFC3339),
		"updatedAt":      t.UpdatedAt.Format(time.RFC3339),
	}
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	tmpls, err := s.store.ListTemplates(r.Context(), tid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	items := make([]map[string]any, 0, len(tmpls))
	for i := range tmpls {
		items = append(items, templateResponse(&tmpls[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": items})
}

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	var req templateReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "bad JSON")
		return
	}
	if req.Name == "" || req.Language == "" || req.BodyText == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "name, language, bodyText are required")
		return
	}
	if req.Category == "" {
		req.Category = string(domain.TemplateUtility)
	}
	now := s.clock.Now()
	t := &domain.Template{
		ID:             idgen.New("tpl"),
		TenantID:       tid,
		Name:           req.Name,
		Category:       domain.TemplateCategory(req.Category),
		Language:       req.Language,
		BodyText:       req.BodyText,
		Purpose:        req.Purpose,
		ApprovalStatus: domain.TmplDraft,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.SaveTemplate(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, templateResponse(t))
}

func (s *Server) submitTemplate(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	id := r.PathValue("id")
	t, err := s.store.GetTemplate(r.Context(), tid, id)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "template_not_found", "No template with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	tenant, err := s.store.GetTenant(r.Context(), tid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	metaID, approval, err := s.metaCli.SubmitTemplate(r.Context(), tenant, t)
	if err != nil {
		writeError(w, http.StatusBadGateway, "meta_error", err.Error())
		return
	}
	t.MetaTemplateID = metaID
	t.ApprovalStatus = domain.ApprovalStatus(approval)
	if t.ApprovalStatus == "" {
		t.ApprovalStatus = domain.TmplPending
	}
	t.UpdatedAt = s.clock.Now()
	if err := s.store.SaveTemplate(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, templateResponse(t))
}
