package api

import (
	"errors"
	"net/http"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/idgen"
	"github.com/zenwraith/flowd/internal/ports"
)

type onboardingReq struct {
	Code          string `json:"code"`
	WABAID        string `json:"wabaId"`
	PhoneNumberID string `json:"phoneNumberId"`
}

// onboarding exchanges an Embedded Signup result for a tenant access token,
// fetches phone-number and catalogue metadata, and creates (or refreshes) the
// tenant + user mapping.
func (s *Server) onboarding(w http.ResponseWriter, r *http.Request) {
	var req onboardingReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body")
		return
	}
	if req.Code == "" || req.WABAID == "" || req.PhoneNumberID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "code, wabaId, phoneNumberId are required")
		return
	}
	id := identityFrom(r)
	if id == nil {
		writeError(w, http.StatusUnauthorized, "invalid_token", "Authenticated user required")
		return
	}

	ctx := r.Context()

	tok, err := s.metaCli.ExchangeEmbeddedSignupCode(ctx, s.cfg.MetaAppID, s.cfg.MetaAppSecret, req.Code)
	if err != nil {
		writeError(w, http.StatusBadGateway, "meta_error", err.Error())
		return
	}

	phone, err := s.metaCli.GetPhoneNumberInfo(ctx, req.PhoneNumberID, tok)
	if err != nil {
		writeError(w, http.StatusBadGateway, "meta_error", err.Error())
		return
	}

	// Catalog id is optional — onboarding succeeds even if no catalogue is linked yet.
	catalogID, _ := s.metaCli.GetWABACatalogID(ctx, req.WABAID, tok)

	now := s.clock.Now()
	tenantID := ""
	if m := mappingFrom(r); m != nil && m.TenantID != "" {
		tenantID = m.TenantID
	} else {
		tenantID = idgen.New("tnt")
	}

	t := &domain.Tenant{
		ID:          tenantID,
		DisplayName: phone.VerifiedName,
		Status:      domain.TenantActive,
		WABA: domain.WABA{
			WABAID:             req.WABAID,
			PhoneNumberID:      req.PhoneNumberID,
			DisplayPhoneNumber: phone.DisplayPhoneNumber,
			AccessToken:        tok,
			CatalogID:          catalogID,
		},
		BillingEnabled: true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.SaveTenant(ctx, t); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Failed to save tenant: "+err.Error())
		return
	}

	mapping := &domain.UserMapping{
		FirebaseUID: id.UID,
		TenantID:    tenantID,
		Role:        domain.RoleOwner,
		Email:       id.Email,
	}
	if err := s.store.SaveUserMapping(ctx, mapping); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Failed to save user mapping")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"tenantId":           tenantID,
		"status":             string(t.Status),
		"displayPhoneNumber": phone.DisplayPhoneNumber,
	})
}

func (s *Server) getTenant(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	if tid == "" {
		writeError(w, http.StatusForbidden, "no_tenant", "User is not associated with a tenant")
		return
	}
	t, err := s.store.GetTenant(r.Context(), tid)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "tenant_not_found", "Tenant not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tenantResponse(t))
}

func tenantResponse(t *domain.Tenant) map[string]any {
	return map[string]any{
		"tenantId":    t.ID,
		"displayName": t.DisplayName,
		"status":      string(t.Status),
		"waba": map[string]any{
			"displayPhoneNumber": t.WABA.DisplayPhoneNumber,
			"catalogId":          t.WABA.CatalogID,
			"billingEnabled":     t.BillingEnabled,
		},
	}
}
