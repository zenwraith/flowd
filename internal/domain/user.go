package domain

// Role is a dashboard user's permission level inside a tenant.
type Role string

const (
	RoleOwner Role = "owner"
	RoleAgent Role = "agent"
)

// UserMapping links a Firebase Auth uid to a tenant and a role. The single
// global users/{uid} collection in Firestore stores these.
type UserMapping struct {
	FirebaseUID string
	TenantID    string
	Role        Role
	Email       string
}

// CanAdminister reports whether the role is allowed to perform owner-only
// actions (catalogue writes, onboarding, templates, automations).
func (r Role) CanAdminister() bool { return r == RoleOwner }
