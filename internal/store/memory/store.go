// Package memory is an in-memory ports.AdminStore implementation for local
// development and tests. NOT for production — the Firestore implementation
// lives in internal/store/firestore.
package memory

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Store is a goroutine-safe in-memory AdminStore. Reads return copies so
// callers cannot mutate stored state except through Save*/Upsert*.
type Store struct {
	mu sync.RWMutex

	tenants       map[string]*domain.Tenant
	phoneIndex    map[string]string // phoneNumberID -> tenantID
	users         map[string]*domain.UserMapping
	conversations map[string]*domain.Conversation         // "tid/cid"
	messages      map[string]*domain.Message              // "tid/cid/mid"
	products      map[string]*domain.Product              // "tid/pid"
	orders        map[string]*domain.Order                // "tid/oid"
	templates     map[string]*domain.Template             // "tid/tplid"
	automations   map[string]*domain.AutomationConfig     // tid
}

var _ ports.AdminStore = (*Store)(nil)

func New() *Store {
	return &Store{
		tenants:       map[string]*domain.Tenant{},
		phoneIndex:    map[string]string{},
		users:         map[string]*domain.UserMapping{},
		conversations: map[string]*domain.Conversation{},
		messages:      map[string]*domain.Message{},
		products:      map[string]*domain.Product{},
		orders:        map[string]*domain.Order{},
		templates:     map[string]*domain.Template{},
		automations:   map[string]*domain.AutomationConfig{},
	}
}

func key2(a, b string) string       { return a + "/" + b }
func key3(a, b, c string) string    { return a + "/" + b + "/" + c }
func hasPrefix(s, prefix string) bool { return strings.HasPrefix(s, prefix) }

// --- Tenants ---

func (s *Store) TenantByPhoneNumberID(_ context.Context, phoneNumberID string) (*domain.Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tid, ok := s.phoneIndex[phoneNumberID]
	if !ok {
		return nil, ports.ErrNotFound
	}
	t, ok := s.tenants[tid]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (s *Store) GetTenant(_ context.Context, tenantID string) (*domain.Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tenants[tenantID]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (s *Store) SaveTenant(_ context.Context, t *domain.Tenant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *t
	s.tenants[t.ID] = &cp
	if t.WABA.PhoneNumberID != "" {
		s.phoneIndex[t.WABA.PhoneNumberID] = t.ID
	}
	return nil
}

// --- Users ---

func (s *Store) GetUserMapping(_ context.Context, firebaseUID string) (*domain.UserMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[firebaseUID]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (s *Store) SaveUserMapping(_ context.Context, m *domain.UserMapping) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *m
	s.users[m.FirebaseUID] = &cp
	return nil
}

// --- Conversations ---

func (s *Store) GetConversation(_ context.Context, tenantID, conversationID string) (*domain.Conversation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.conversations[key2(tenantID, conversationID)]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (s *Store) SaveConversation(_ context.Context, c *domain.Conversation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *c
	s.conversations[key2(c.TenantID, c.ID)] = &cp
	return nil
}

// --- Messages ---

func (s *Store) UpsertMessage(_ context.Context, m *domain.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key3(m.TenantID, m.ConversationID, m.ID)
	if _, exists := s.messages[k]; exists {
		return nil // idempotent
	}
	cp := *m
	s.messages[k] = &cp
	return nil
}

func (s *Store) UpdateMessageStatus(_ context.Context, tenantID string, u domain.StatusUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.messages[key3(tenantID, u.ConversationID, u.MessageID)]
	if !ok {
		return nil
	}
	m.ApplyStatus(u)
	return nil
}

func (s *Store) GetMessage(_ context.Context, tenantID, conversationID, messageID string) (*domain.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.messages[key3(tenantID, conversationID, messageID)]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *m
	return &cp, nil
}

// --- Products ---

func (s *Store) ListProducts(_ context.Context, tenantID string, limit int, cursor string) ([]domain.Product, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefix := tenantID + "/"
	var out []domain.Product
	for k, p := range s.products {
		if hasPrefix(k, prefix) {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return paginate(out, limit, cursor, func(p domain.Product) string { return p.ID })
}

func (s *Store) GetProduct(_ context.Context, tenantID, id string) (*domain.Product, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.products[key2(tenantID, id)]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *Store) SaveProduct(_ context.Context, p *domain.Product) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *p
	s.products[key2(p.TenantID, p.ID)] = &cp
	return nil
}

func (s *Store) DeleteProduct(_ context.Context, tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.products, key2(tenantID, id))
	return nil
}

// --- Orders ---

func (s *Store) ListOrders(_ context.Context, tenantID, lifecycleFilter string, limit int, cursor string) ([]domain.Order, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefix := tenantID + "/"
	var out []domain.Order
	for k, o := range s.orders {
		if !hasPrefix(k, prefix) {
			continue
		}
		if lifecycleFilter != "" && string(o.Lifecycle) != lifecycleFilter {
			continue
		}
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return paginate(out, limit, cursor, func(o domain.Order) string { return o.ID })
}

func (s *Store) GetOrder(_ context.Context, tenantID, id string) (*domain.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[key2(tenantID, id)]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *o
	return &cp, nil
}

func (s *Store) SaveOrder(_ context.Context, o *domain.Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *o
	s.orders[key2(o.TenantID, o.ID)] = &cp
	return nil
}

// --- Templates ---

func (s *Store) ListTemplates(_ context.Context, tenantID string) ([]domain.Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefix := tenantID + "/"
	var out []domain.Template
	for k, t := range s.templates {
		if hasPrefix(k, prefix) {
			out = append(out, *t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) GetTemplate(_ context.Context, tenantID, id string) (*domain.Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.templates[key2(tenantID, id)]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (s *Store) TemplateByPurpose(_ context.Context, tenantID, purpose string) (*domain.Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefix := tenantID + "/"
	for k, t := range s.templates {
		if !hasPrefix(k, prefix) {
			continue
		}
		if t.Purpose == purpose && t.ApprovalStatus == domain.TmplApproved {
			cp := *t
			return &cp, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (s *Store) SaveTemplate(_ context.Context, t *domain.Template) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *t
	s.templates[key2(t.TenantID, t.ID)] = &cp
	return nil
}

// --- Automations ---

func (s *Store) GetAutomationConfig(_ context.Context, tenantID string) (*domain.AutomationConfig, error) {
	s.mu.RLock()
	cfg, ok := s.automations[tenantID]
	s.mu.RUnlock()
	if ok {
		cp := *cfg
		return &cp, nil
	}
	def := domain.DefaultAutomationConfig(tenantID)
	return &def, nil
}

func (s *Store) SaveAutomationConfig(_ context.Context, cfg *domain.AutomationConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *cfg
	s.automations[cfg.TenantID] = &cp
	return nil
}

// paginate is a generic cursor pager over a stable-sorted slice. Cursor is the
// id of the last item from the previous page.
func paginate[T any](items []T, limit int, cursor string, idOf func(T) string) ([]T, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	start := 0
	if cursor != "" {
		for i, it := range items {
			if idOf(it) == cursor {
				start = i + 1
				break
			}
		}
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	page := items[start:end]
	next := ""
	if end < len(items) && len(page) > 0 {
		next = idOf(page[len(page)-1])
	}
	return page, next, nil
}
