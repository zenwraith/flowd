// Package auth verifies a request's bearer token and produces an Identity. It
// is the boundary between the dashboard's Firebase Auth users and flowd's
// per-tenant authorisation. The middleware that resolves an Identity to a
// (tenantID, role) lives in internal/api.
package auth

import "context"

// Identity is what a Verifier returns on a valid token.
type Identity struct {
	UID   string // Firebase Auth uid
	Email string
}

// Verifier validates a bearer token and returns the caller's identity.
type Verifier interface {
	Verify(ctx context.Context, idToken string) (*Identity, error)
}
