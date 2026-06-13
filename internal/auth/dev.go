package auth

import (
	"context"
	"errors"
	"strings"
)

// DevVerifier accepts tokens of the form "dev:<uid>[:<email>]" and trusts them
// at face value. Local development only — NEVER wire into production.
type DevVerifier struct{}

func (DevVerifier) Verify(_ context.Context, idToken string) (*Identity, error) {
	if !strings.HasPrefix(idToken, "dev:") {
		return nil, errors.New("auth: not a dev token (expected 'dev:<uid>[:<email>]')")
	}
	parts := strings.SplitN(strings.TrimPrefix(idToken, "dev:"), ":", 2)
	if parts[0] == "" {
		return nil, errors.New("auth: dev token missing uid")
	}
	id := &Identity{UID: parts[0]}
	if len(parts) == 2 {
		id.Email = parts[1]
	}
	return id, nil
}
