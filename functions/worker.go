package functions

import (
	"net/http"

	flowdpubsub "github.com/zenwraith/flowd/internal/queue/pubsub"
)

// Worker builds the Pub/Sub push worker HTTP handler. Pub/Sub delivers an
// envelope, the worker decodes it and runs the auto-reply engine.
func Worker(deps *Deps) http.Handler {
	return flowdpubsub.PushHandler(deps.Engine)
}
