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

type productReq struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	PriceMinor  int64    `json:"priceMinor"`
	Currency    string   `json:"currency"`
	Stock       int      `json:"stock"`
	ImageURLs   []string `json:"imageUrls"`
	RetailerID  string   `json:"retailerId"`
}

func productResponse(p *domain.Product) map[string]any {
	return map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"description": p.Description,
		"priceMinor":  p.PriceMinor,
		"currency":    p.Currency,
		"stock":       p.Stock,
		"imageUrls":   p.ImageURLs,
		"retailerId":  p.RetailerID,
		"metaItemId":  p.MetaItemID,
		"syncState":   string(p.SyncState),
		"syncError":   p.SyncError,
		"createdAt":   p.CreatedAt.Format(time.RFC3339),
		"updatedAt":   p.UpdatedAt.Format(time.RFC3339),
	}
}

func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	if tid == "" {
		writeError(w, http.StatusForbidden, "no_tenant", "tenant required")
		return
	}
	limit, cursor := paginationParams(r)
	products, next, err := s.store.ListProducts(r.Context(), tid, limit, cursor)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	items := make([]map[string]any, 0, len(products))
	for i := range products {
		items = append(items, productResponse(&products[i]))
	}
	out := map[string]any{"products": items}
	if next == "" {
		out["nextCursor"] = nil
	} else {
		out["nextCursor"] = next
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getProduct(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	id := r.PathValue("id")
	p, err := s.store.GetProduct(r.Context(), tid, id)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product_not_found", "No product with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, productResponse(p))
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	var req productReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "bad JSON")
		return
	}
	if req.Name == "" || req.Currency == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "name and currency are required")
		return
	}
	now := s.clock.Now()
	p := &domain.Product{
		ID:          idgen.New("prd"),
		TenantID:    tid,
		Name:        req.Name,
		Description: req.Description,
		PriceMinor:  req.PriceMinor,
		Currency:    req.Currency,
		Stock:       req.Stock,
		ImageURLs:   req.ImageURLs,
		RetailerID:  req.RetailerID,
		SyncState:   domain.SyncPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if p.RetailerID == "" {
		p.RetailerID = p.ID
	}
	if err := s.store.SaveProduct(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	go s.syncProductAsync(p.TenantID, p.ID)
	writeJSON(w, http.StatusCreated, productResponse(p))
}

func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	id := r.PathValue("id")
	var req productReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "bad JSON")
		return
	}
	p, err := s.store.GetProduct(r.Context(), tid, id)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product_not_found", "No product with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	p.Name, p.Description = req.Name, req.Description
	p.PriceMinor, p.Currency, p.Stock = req.PriceMinor, req.Currency, req.Stock
	p.ImageURLs = req.ImageURLs
	if req.RetailerID != "" {
		p.RetailerID = req.RetailerID
	}
	p.SyncState = domain.SyncPending
	p.SyncError = ""
	p.UpdatedAt = s.clock.Now()
	if err := s.store.SaveProduct(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	go s.syncProductAsync(p.TenantID, p.ID)
	writeJSON(w, http.StatusOK, productResponse(p))
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	id := r.PathValue("id")
	p, err := s.store.GetProduct(r.Context(), tid, id)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product_not_found", "No product with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if p.MetaItemID != "" {
		if tenant, terr := s.store.GetTenant(r.Context(), tid); terr == nil {
			if derr := s.catalogSync.DeleteItem(r.Context(), tenant, p.MetaItemID); derr != nil {
				log.Printf("catalog delete: %v", derr) // non-fatal
			}
		}
	}
	if err := s.store.DeleteProduct(r.Context(), tid, id); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resyncProduct(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	id := r.PathValue("id")
	p, err := s.store.GetProduct(r.Context(), tid, id)
	if errors.Is(err, ports.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product_not_found", "No product with that id")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	p.SyncState = domain.SyncPending
	p.SyncError = ""
	p.UpdatedAt = s.clock.Now()
	if err := s.store.SaveProduct(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	go s.syncProductAsync(p.TenantID, p.ID)
	writeJSON(w, http.StatusOK, productResponse(p))
}

// syncProductAsync calls the Meta Catalog API to project a product and updates
// the local sync state. It runs on a detached context so it survives the request.
func (s *Server) syncProductAsync(tenantID, productID string) {
	ctx := context.Background()
	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		log.Printf("sync: load tenant: %v", err)
		return
	}
	p, err := s.store.GetProduct(ctx, tenantID, productID)
	if err != nil {
		log.Printf("sync: load product: %v", err)
		return
	}
	metaID, err := s.catalogSync.UpsertItem(ctx, tenant, p)
	if err != nil {
		p.SyncState = domain.SyncFailed
		p.SyncError = err.Error()
	} else {
		if metaID != "" {
			p.MetaItemID = metaID
		}
		p.SyncState = domain.SyncSynced
		p.SyncError = ""
	}
	p.UpdatedAt = s.clock.Now()
	if err := s.store.SaveProduct(ctx, p); err != nil {
		log.Printf("sync: save product: %v", err)
	}
}
