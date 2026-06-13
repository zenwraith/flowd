// Package api exposes the dashboard HTTP API. The contract lives in
// docs/03-api-contract.md and is the seam between the Go backend and the
// Flutter dashboard.
package api

import (
	"net/http"

	"github.com/zenwraith/flowd/internal/auth"
	"github.com/zenwraith/flowd/internal/platform/meta"
	"github.com/zenwraith/flowd/internal/ports"
)

// Config holds the platform-level settings the API server needs.
type Config struct {
	MetaAppID     string // app id for Embedded Signup token exchange
	MetaAppSecret string
}

// Server holds all dependencies the dashboard API handlers need.
type Server struct {
	store       ports.AdminStore
	messenger   ports.Messenger
	catalogSync ports.CatalogSync
	media       ports.MediaUploader
	verifier    auth.Verifier
	clock       ports.Clock
	metaCli     *meta.Client
	cfg         Config
}

// NewServer wires the API server.
func NewServer(
	store ports.AdminStore,
	messenger ports.Messenger,
	catalogSync ports.CatalogSync,
	media ports.MediaUploader,
	verifier auth.Verifier,
	clock ports.Clock,
	metaCli *meta.Client,
	cfg Config,
) *Server {
	return &Server{
		store:       store,
		messenger:   messenger,
		catalogSync: catalogSync,
		media:       media,
		verifier:    verifier,
		clock:       clock,
		metaCli:     metaCli,
		cfg:         cfg,
	}
}

// Routes returns the HTTP handler for the dashboard API. Every endpoint is
// scoped to the caller's tenant; cross-tenant access is impossible by
// construction (Server resolves tenantID from the auth token, never the body).
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Public.
	mux.HandleFunc("GET /v1/health", s.health)

	// Convenience composers.
	a := s.auth                                                                                  // auth-only
	o := func(h http.HandlerFunc) http.HandlerFunc { return s.auth(s.ownerOnly(h)) }              // auth + owner

	// Onboarding & tenant.
	mux.HandleFunc("POST /v1/onboarding/embedded-signup", o(s.onboarding))
	mux.HandleFunc("GET /v1/tenant", a(s.getTenant))

	// Catalogue.
	mux.HandleFunc("GET /v1/products", a(s.listProducts))
	mux.HandleFunc("GET /v1/products/{id}", a(s.getProduct))
	mux.HandleFunc("POST /v1/products", o(s.createProduct))
	mux.HandleFunc("PUT /v1/products/{id}", o(s.updateProduct))
	mux.HandleFunc("DELETE /v1/products/{id}", o(s.deleteProduct))
	mux.HandleFunc("POST /v1/products/{id}/resync", o(s.resyncProduct))
	mux.HandleFunc("POST /v1/media", o(s.uploadMedia))

	// Conversations.
	mux.HandleFunc("POST /v1/conversations/{cid}/messages", a(s.sendAgentMessage))
	mux.HandleFunc("POST /v1/conversations/{cid}/takeover", a(s.takeoverConversation))
	mux.HandleFunc("POST /v1/conversations/{cid}/release", a(s.releaseConversation))
	mux.HandleFunc("POST /v1/conversations/{cid}/read", a(s.readConversation))

	// Orders.
	mux.HandleFunc("GET /v1/orders", a(s.listOrders))
	mux.HandleFunc("GET /v1/orders/{id}", a(s.getOrder))
	mux.HandleFunc("POST /v1/orders/{id}/transition", a(s.transitionOrder))

	// Templates.
	mux.HandleFunc("GET /v1/templates", o(s.listTemplates))
	mux.HandleFunc("POST /v1/templates", o(s.createTemplate))
	mux.HandleFunc("POST /v1/templates/{id}/submit", o(s.submitTemplate))

	// Automations.
	mux.HandleFunc("GET /v1/automations", o(s.getAutomations))
	mux.HandleFunc("PUT /v1/automations", o(s.putAutomations))

	return cors(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
