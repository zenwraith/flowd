// Package domain holds flowd's infrastructure-agnostic core: entities and the
// platform-neutral message types. It depends on nothing but the standard
// library — no database, HTTP, or vendor SDK types appear here. See
// docs/01-architecture.md §4.
package domain

import "time"

// TenantStatus is the lifecycle state of a tenant (a business using flowd).
type TenantStatus string

const (
	TenantOnboarding TenantStatus = "onboarding"
	TenantActive     TenantStatus = "active"
	TenantSuspended  TenantStatus = "suspended"
)

// Tenant is a business using flowd. Each tenant owns exactly one WABA in V1.
type Tenant struct {
	ID             string
	DisplayName    string
	Status         TenantStatus
	WABA           WABA
	BillingEnabled bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// WABA holds the WhatsApp Business Account connection for a tenant.
// AccessToken is held decrypted in memory only; it is stored encrypted at rest.
type WABA struct {
	WABAID             string
	PhoneNumberID      string
	DisplayPhoneNumber string
	AccessToken        string
	CatalogID          string
}

// IsActive reports whether the tenant may send and receive messages.
func (t Tenant) IsActive() bool { return t.Status == TenantActive }
