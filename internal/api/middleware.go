package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/zenwraith/flowd/internal/auth"
	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Context keys used to attach the authenticated identity and tenant mapping
// to the request context. The unexported type prevents external collisions.
type ctxKey int

const (
	ctxIdentity ctxKey = iota
	ctxMapping
)

// identityFrom returns the verified caller identity, or nil if the request is
// unauthenticated.
func identityFrom(r *http.Request) *auth.Identity {
	v, _ := r.Context().Value(ctxIdentity).(*auth.Identity)
	return v
}

// mappingFrom returns the caller's tenant mapping, or nil if the user is
// authenticated but not yet associated with any tenant (mid-onboarding).
func mappingFrom(r *http.Request) *domain.UserMapping {
	v, _ := r.Context().Value(ctxMapping).(*domain.UserMapping)
	return v
}

// tenantOf returns the caller's tenant id, or "" if not associated.
func tenantOf(r *http.Request) string {
	if m := mappingFrom(r); m != nil {
		return m.TenantID
	}
	return ""
}

// auth verifies the bearer token and resolves the user's tenant mapping.
// Handlers further down the chain read the identity/mapping from the context.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "missing_token", "Authorization bearer token required")
			return
		}
		id, err := s.verifier.Verify(r.Context(), token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid_token", "Invalid or expired auth token")
			return
		}
		ctx := context.WithValue(r.Context(), ctxIdentity, id)

		m, err := s.store.GetUserMapping(r.Context(), id.UID)
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, "internal", "Failed to resolve user mapping")
			return
		}
		if m != nil {
			ctx = context.WithValue(ctx, ctxMapping, m)
		}
		next(w, r.WithContext(ctx))
	}
}

// ownerOnly rejects requests whose caller is not an owner of the tenant. The
// onboarding endpoint is allowed without a mapping — it is what creates one.
func (s *Server) ownerOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m := mappingFrom(r)
		if m == nil {
			if isOnboardingPath(r.URL.Path) {
				next(w, r)
				return
			}
			writeError(w, http.StatusForbidden, "no_tenant", "User is not associated with a tenant")
			return
		}
		if !m.Role.CanAdminister() {
			writeError(w, http.StatusForbidden, "forbidden", "Owner role required")
			return
		}
		next(w, r)
	}
}

func isOnboardingPath(p string) bool {
	return strings.HasSuffix(p, "/onboarding/embedded-signup")
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(h, prefix))
}

// cors is a permissive CORS layer for V1. Tighten Allow-Origin for production.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Max-Age", "600")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
