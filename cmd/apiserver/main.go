// Command apiserver runs the flowd dashboard API service.
//
// Locally: `go run ./cmd/apiserver` (listens on $PORT, default 8080).
// On Cloud Run the same binary serves the container; $PORT is injected.
package main

import (
	"context"
	"log"
	"net/http"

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

	addr := ":" + cfg.Port
	log.Printf("flowd api service listening on %s — %s", addr, cfg)
	if err := http.ListenAndServe(addr, functions.API(deps, cfg)); err != nil {
		log.Fatalf("api service stopped: %v", err)
	}
}
