// Package ports declares the interfaces the flowd core depends on. The core
// (domain, webhook pipeline, auto-reply engine) talks only to these
// interfaces; concrete implementations (Firestore, Meta, Pub/Sub, GCS) live
// in adapter packages and are wired together in functions/. See
// docs/01-architecture.md §4.
package ports

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
)

// ErrNotFound is returned by reads when the entity does not exist.
var ErrNotFound = errors.New("not found")

// Clock abstracts the current time so logic stays testable.
type Clock interface {
	Now() time.Time
}

// Store is the minimal persistence interface used by the webhook pipeline and
// the auto-reply engine. It is intentionally small; the broader interface for
// dashboard API handlers is AdminStore below.
type Store interface {
	TenantByPhoneNumberID(ctx context.Context, phoneNumberID string) (*domain.Tenant, error)
	GetTenant(ctx context.Context, tenantID string) (*domain.Tenant, error)
	SaveTenant(ctx context.Context, t *domain.Tenant) error

	GetConversation(ctx context.Context, tenantID, conversationID string) (*domain.Conversation, error)
	SaveConversation(ctx context.Context, c *domain.Conversation) error

	UpsertMessage(ctx context.Context, m *domain.Message) error
	UpdateMessageStatus(ctx context.Context, tenantID string, u domain.StatusUpdate) error

	GetAutomationConfig(ctx context.Context, tenantID string) (*domain.AutomationConfig, error)
}

// AdminStore extends Store with the CRUD operations the dashboard API uses.
// One concrete implementation (Firestore in prod, memory in dev) satisfies
// both interfaces.
type AdminStore interface {
	Store

	GetUserMapping(ctx context.Context, firebaseUID string) (*domain.UserMapping, error)
	SaveUserMapping(ctx context.Context, m *domain.UserMapping) error

	ListProducts(ctx context.Context, tenantID string, limit int, cursor string) ([]domain.Product, string, error)
	GetProduct(ctx context.Context, tenantID, id string) (*domain.Product, error)
	SaveProduct(ctx context.Context, p *domain.Product) error
	DeleteProduct(ctx context.Context, tenantID, id string) error

	ListOrders(ctx context.Context, tenantID, lifecycleFilter string, limit int, cursor string) ([]domain.Order, string, error)
	GetOrder(ctx context.Context, tenantID, id string) (*domain.Order, error)
	SaveOrder(ctx context.Context, o *domain.Order) error

	ListTemplates(ctx context.Context, tenantID string) ([]domain.Template, error)
	GetTemplate(ctx context.Context, tenantID, id string) (*domain.Template, error)
	TemplateByPurpose(ctx context.Context, tenantID, purpose string) (*domain.Template, error)
	SaveTemplate(ctx context.Context, t *domain.Template) error

	SaveAutomationConfig(ctx context.Context, cfg *domain.AutomationConfig) error

	GetMessage(ctx context.Context, tenantID, conversationID, messageID string) (*domain.Message, error)
}

// Messenger is the outbound messaging port. Platform-agnostic — the Meta
// adapter implements it today; another channel implements the same interface
// tomorrow (PRD NFR-6).
type Messenger interface {
	Send(ctx context.Context, tenant *domain.Tenant, reply domain.SystemReply) (messageID string, err error)
}

// Queue is the async-work port. The webhook pipeline publishes inbound
// messages here (L4); a worker consumes them and runs the engine (L5–L7).
type Queue interface {
	PublishInbound(ctx context.Context, msg domain.SystemMessage) error
}

// CatalogSync projects local products onto the platform catalogue.
type CatalogSync interface {
	UpsertItem(ctx context.Context, tenant *domain.Tenant, p *domain.Product) (metaItemID string, err error)
	DeleteItem(ctx context.Context, tenant *domain.Tenant, metaItemID string) error
}

// MediaUploader stores binary media (catalogue images, etc.) and returns a
// publicly-accessible URL Meta can fetch.
type MediaUploader interface {
	Upload(ctx context.Context, tenantID, filename, contentType string, body io.Reader) (publicURL string, err error)
}

// TokenCrypto encrypts/decrypts tenant access tokens at rest (PRD NFR-4).
type TokenCrypto interface {
	Encrypt(plaintext string) ([]byte, error)
	Decrypt(ciphertext []byte) (string, error)
}
