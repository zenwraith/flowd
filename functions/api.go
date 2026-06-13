package functions

import (
	"net/http"

	"github.com/zenwraith/flowd/internal/api"
	"github.com/zenwraith/flowd/internal/config"
)

// API builds the dashboard API service HTTP handler.
func API(deps *Deps, cfg *config.Config) http.Handler {
	return api.NewServer(
		deps.Store,
		deps.Messenger,
		deps.CatalogSync,
		deps.Media,
		deps.Verifier,
		deps.Clock,
		deps.MetaClient,
		api.Config{
			MetaAppID:     cfg.MetaAppID,
			MetaAppSecret: cfg.MetaAppSecret,
		},
	).Routes()
}
