package domain

import "strings"

// MatchType is how a QnA rule matches an incoming message.
type MatchType string

const (
	MatchContains MatchType = "contains" // any keyword appears in the message
	MatchExact    MatchType = "exact"    // the message equals a keyword
)

// QnARule is one keyword-based auto-reply rule.
type QnARule struct {
	ID        string
	Enabled   bool
	Keywords  []string
	MatchType MatchType
	ReplyText string
}

// matches reports whether the rule fires for the given (lower-cased) text.
func (r QnARule) matches(lower string) bool {
	if !r.Enabled {
		return false
	}
	for _, kw := range r.Keywords {
		kw = strings.ToLower(strings.TrimSpace(kw))
		if kw == "" {
			continue
		}
		switch r.MatchType {
		case MatchExact:
			if lower == kw {
				return true
			}
		default: // MatchContains
			if strings.Contains(lower, kw) {
				return true
			}
		}
	}
	return false
}

// AutomationConfig is a tenant's auto-reply configuration.
type AutomationConfig struct {
	TenantID         string
	AutoReplyEnabled bool
	OrderFlowEnabled bool
	QnARules         []QnARule
	FallbackReply    string
}

// Match returns the first enabled rule that fires for text, or nil if none do.
func (a AutomationConfig) Match(text string) *QnARule {
	lower := strings.ToLower(strings.TrimSpace(text))
	for i := range a.QnARules {
		if a.QnARules[i].matches(lower) {
			return &a.QnARules[i]
		}
	}
	return nil
}

// DefaultAutomationConfig returns a sensible starting configuration for a new
// tenant: auto-reply on, order flow on, and a single fallback reply.
func DefaultAutomationConfig(tenantID string) AutomationConfig {
	return AutomationConfig{
		TenantID:         tenantID,
		AutoReplyEnabled: true,
		OrderFlowEnabled: true,
		FallbackReply:    "Thanks for your message! An agent will reply shortly.",
	}
}
