package functions

import (
	"net/http"

	"github.com/zenwraith/flowd/internal/config"
	"github.com/zenwraith/flowd/internal/webhook"
)

// Webhook builds the Meta webhook service HTTP handler.
func Webhook(deps *Deps, cfg *config.Config) http.Handler {
	return webhook.NewHandler(
		cfg.WebhookVerifyToken,
		cfg.MetaAppSecret,
		deps.Store,
		deps.Queue,
		deps.Clock,
	)
}
