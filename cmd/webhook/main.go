// Command webhook runs the flowd Meta webhook service.
//
// Locally: `go run ./cmd/webhook` (listens on $PORT, default 8081 so it does
// not clash with the API service). Expose it to Meta during development with a
// tunnel, e.g. `ngrok http 8081`.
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
		port = "8081"
	}
	addr := ":" + port
	log.Printf("flowd webhook service listening on %s — %s", addr, cfg)
	if err := http.ListenAndServe(addr, functions.Webhook(deps, cfg)); err != nil {
		log.Fatalf("webhook service stopped: %v", err)
	}
}
