// Package functions wires concrete adapters to the flowd core and exposes
// ready-to-serve HTTP handlers for the API, webhook, and worker services.
// This is the only package that assembles concrete implementations
// (docs/01-architecture.md §13).
package functions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	gcpfirestore "cloud.google.com/go/firestore"
	gcppubsub "cloud.google.com/go/pubsub"
	gcpstorage "cloud.google.com/go/storage"

	"github.com/zenwraith/flowd/internal/auth"
	"github.com/zenwraith/flowd/internal/autoreply"
	"github.com/zenwraith/flowd/internal/config"
	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/platform/gcs"
	"github.com/zenwraith/flowd/internal/platform/meta"
	"github.com/zenwraith/flowd/internal/ports"
	flowdpubsub "github.com/zenwraith/flowd/internal/queue/pubsub"
	"github.com/zenwraith/flowd/internal/secret"
	fsstore "github.com/zenwraith/flowd/internal/store/firestore"
	"github.com/zenwraith/flowd/internal/store/memory"
)

// Deps holds every wired component. Build returns one; the various services
// (API, webhook, worker) take this and pull the bits they need.
type Deps struct {
	Store       ports.AdminStore
	Messenger   ports.Messenger
	CatalogSync ports.CatalogSync
	Media       ports.MediaUploader
	Verifier    auth.Verifier
	Clock       ports.Clock
	Engine      *autoreply.Engine
	MetaClient  *meta.Client
	Queue       ports.Queue

	// retained for Close()
	fsCli      *gcpfirestore.Client
	psCli      *gcppubsub.Client
	storageCli *gcpstorage.Client
	publisher  *flowdpubsub.Publisher
}

// Build assembles all adapters from the environment. Strategy:
//   - Firestore store if GCP_PROJECT_ID is set, in-memory otherwise.
//   - Pub/Sub queue if PUBSUB_TOPIC + project are set, in-process otherwise.
//   - Cloud Storage media uploader if STORAGE_BUCKET + project are set.
//   - Firebase Auth if credentials work, dev header-token verifier otherwise.
//
// In prod, missing GCP/Meta config is fatal (see config.MissingProdKeys).
func Build(ctx context.Context, cfg *config.Config) (*Deps, error) {
	d := &Deps{Clock: realClock{}}

	// Token encryption.
	var tc ports.TokenCrypto
	if cfg.TokenEncryptionKey != "" {
		c, err := secret.New(cfg.TokenEncryptionKey)
		if err != nil {
			return nil, fmt.Errorf("token crypto: %w", err)
		}
		tc = c
	} else {
		if cfg.IsProd() {
			return nil, errors.New("TOKEN_ENCRYPTION_KEY is required in prod")
		}
		log.Println("functions: WARNING using plaintext token storage (dev only)")
		tc = secret.PlainText{}
	}

	// Store.
	if cfg.GCPProjectID != "" {
		fsCli, err := gcpfirestore.NewClient(ctx, cfg.GCPProjectID)
		if err != nil {
			return nil, fmt.Errorf("firestore: %w", err)
		}
		d.fsCli = fsCli
		d.Store = fsstore.New(fsCli, tc)
		log.Printf("functions: using Firestore store (project=%s)", cfg.GCPProjectID)
	} else {
		if cfg.IsProd() {
			return nil, errors.New("GCP_PROJECT_ID required in prod")
		}
		d.Store = memory.New()
		log.Println("functions: using in-memory store (dev only)")
	}

	// Auth verifier.
	if v, err := auth.NewFirebase(ctx); err == nil {
		d.Verifier = v
		log.Println("functions: using Firebase Auth verifier")
	} else {
		if cfg.IsProd() {
			return nil, fmt.Errorf("firebase auth: %w", err)
		}
		d.Verifier = auth.DevVerifier{}
		log.Printf("functions: using dev verifier (Firebase init failed: %v)", err)
	}

	// Meta API clients.
	d.MetaClient = meta.NewClient(cfg.MetaGraphBaseURL, cfg.MetaAPIVersion)
	d.Messenger = d.MetaClient
	d.CatalogSync = meta.NewCatalogClient(cfg.MetaGraphBaseURL, cfg.MetaAPIVersion)

	// Media uploader.
	if cfg.StorageBucket != "" && cfg.GCPProjectID != "" {
		sc, err := gcpstorage.NewClient(ctx)
		if err != nil {
			return nil, fmt.Errorf("storage: %w", err)
		}
		d.storageCli = sc
		d.Media = gcs.New(sc, cfg.StorageBucket)
	} else {
		d.Media = noopMedia{}
		if cfg.IsProd() {
			log.Println("functions: WARNING STORAGE_BUCKET not set in prod — media uploads will fail")
		}
	}

	// Engine (depends on Store + Messenger + Clock).
	d.Engine = autoreply.NewEngine(d.Store, d.Messenger, d.Clock)

	// Queue.
	pubsubTopic := os.Getenv("PUBSUB_TOPIC")
	if pubsubTopic != "" && cfg.GCPProjectID != "" {
		psCli, err := gcppubsub.NewClient(ctx, cfg.GCPProjectID)
		if err != nil {
			return nil, fmt.Errorf("pubsub: %w", err)
		}
		d.psCli = psCli
		pub := flowdpubsub.NewPublisher(psCli, pubsubTopic)
		d.publisher = pub
		d.Queue = pub
		log.Printf("functions: using Pub/Sub queue (topic=%s)", pubsubTopic)
	} else {
		if cfg.IsProd() {
			log.Println("functions: WARNING PUBSUB_TOPIC not set in prod — falling back to in-process queue")
		}
		d.Queue = directQueue{engine: d.Engine}
	}

	return d, nil
}

// Close releases GCP clients and flushes the Pub/Sub publisher.
func (d *Deps) Close() {
	if d.publisher != nil {
		d.publisher.Stop()
	}
	closeIfPresent(d.psCli, "pubsub")
	closeIfPresent(d.storageCli, "storage")
	closeIfPresent(d.fsCli, "firestore")
}

func closeIfPresent(c io.Closer, name string) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("close %s: %v", name, err)
	}
}

// realClock is the production ports.Clock.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

// directQueue runs the auto-reply engine in-process. V1 dev wiring; prod uses
// Pub/Sub via flowdpubsub.Publisher.
type directQueue struct {
	engine *autoreply.Engine
}

var _ ports.Queue = directQueue{}

func (q directQueue) PublishInbound(_ context.Context, msg domain.SystemMessage) error {
	go func() {
		if err := q.engine.Handle(context.Background(), msg); err != nil {
			log.Printf("autoreply: handle message %s: %v", msg.MessageID, err)
		}
	}()
	return nil
}

// noopMedia errors on Upload — used when the storage bucket is not configured.
type noopMedia struct{}

var _ ports.MediaUploader = noopMedia{}

func (noopMedia) Upload(_ context.Context, _, _, _ string, _ io.Reader) (string, error) {
	return "", errors.New("media uploader not configured (STORAGE_BUCKET unset)")
}
