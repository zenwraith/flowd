package domain

import "time"

// SyncState tracks whether a product has been projected onto the Meta catalogue.
type SyncState string

const (
	SyncPending SyncState = "pending"
	SyncSynced  SyncState = "synced"
	SyncFailed  SyncState = "failed"
)

// Product is a catalogue item. flowd is the source of truth; the Meta
// catalogue is a projection kept in sync by CatalogSync. See architecture §7.
type Product struct {
	ID          string
	TenantID    string
	Name        string
	Description string
	PriceMinor  int64 // price in minor units (paise); never a float
	Currency    string
	Stock       int
	ImageURLs   []string
	RetailerID  string // stable SKU, used as the catalogue retailer id
	MetaItemID  string // catalogue item id once synced; empty until then
	SyncState   SyncState
	SyncError   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Availability maps stock to the WhatsApp catalogue availability value.
// WhatsApp shows availability, not counts.
func (p Product) Availability() string {
	if p.Stock > 0 {
		return "in stock"
	}
	return "out of stock"
}

// InStock reports whether the product can currently be ordered.
func (p Product) InStock() bool { return p.Stock > 0 }
