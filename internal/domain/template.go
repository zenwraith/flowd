package domain

import "time"

// TemplateCategory is Meta's billing/policy category for a message template.
type TemplateCategory string

const (
	TemplateUtility        TemplateCategory = "utility"
	TemplateMarketing      TemplateCategory = "marketing"
	TemplateAuthentication TemplateCategory = "authentication"
)

// ApprovalStatus is the Meta approval state of a template.
type ApprovalStatus string

const (
	TmplDraft    ApprovalStatus = "draft"
	TmplPending  ApprovalStatus = "pending"
	TmplApproved ApprovalStatus = "approved"
	TmplRejected ApprovalStatus = "rejected"
)

// Template is a WhatsApp message template managed by the tenant.
type Template struct {
	ID             string
	TenantID       string
	Name           string
	Category       TemplateCategory
	Language       string
	BodyText       string
	MetaTemplateID string
	ApprovalStatus ApprovalStatus
	Purpose        string // internal tag e.g. "order_packed", "order_shipped"
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// IsUsable reports whether the template may be sent to customers.
func (t Template) IsUsable() bool { return t.ApprovalStatus == TmplApproved }
