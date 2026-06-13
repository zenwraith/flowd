// Command worker runs the flowd Pub/Sub push worker.
//
// The worker receives Pub/Sub push deliveries (HTTP POSTs from a Pub/Sub
// subscription), decodes the envelope, and runs the auto-reply engine
// (pipeline L5–L7 per docs/01-architecture.md §5).
//
// Locally: `go run ./cmd/worker` (listens on $PORT, default 8082).
package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/zenwraith/flowd/functions"
	"github.com/zenwraith/flowd/internal/config"
)

func main() {
	ctx := context.Background()
	cfg := config.Load()
	if missing := cfg.MissingProdKeys(); len(missing) > 0 {
		log.Printf("config: missing %v — ok for dev, required in prod", missing)
	}

	deps, err := functions.Build(ctx, cfg)
	if err != nil {
		log.Fatalf("functions.Build: %v", err)
	}
	defer deps.Close()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}
	addr := ":" + port
	log.Printf("flowd worker service listening on %s — %s", addr, cfg)
	if err := http.ListenAndServe(addr, functions.Worker(deps)); err != nil {
		log.Fatalf("worker service stopped: %v", err)
	}
}
