// Package firestore is the production ports.AdminStore implementation backed
// by Cloud Firestore. Document layout matches docs/02-data-model.md exactly so
// the Flutter dashboard's direct Firestore reads see the documented shape.
package firestore

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Store implements ports.AdminStore against Cloud Firestore.
type Store struct {
	cli *firestore.Client
	tc  ports.TokenCrypto
}

var _ ports.AdminStore = (*Store)(nil)

// New builds a Firestore-backed store. The TokenCrypto encrypts the per-tenant
// Meta access token at rest (NFR-4).
func New(cli *firestore.Client, tc ports.TokenCrypto) *Store {
	return &Store{cli: cli, tc: tc}
}

// --- collection / document ref helpers ---

func (s *Store) tenantRef(tid string) *firestore.DocumentRef {
	return s.cli.Collection("tenants").Doc(tid)
}
func (s *Store) phoneIndexRef(pnid string) *firestore.DocumentRef {
	return s.cli.Collection("phone_index").Doc(pnid)
}
func (s *Store) userRef(uid string) *firestore.DocumentRef {
	return s.cli.Collection("users").Doc(uid)
}
func (s *Store) productsCol(tid string) *firestore.CollectionRef {
	return s.tenantRef(tid).Collection("products")
}
func (s *Store) conversationsCol(tid string) *firestore.CollectionRef {
	return s.tenantRef(tid).Collection("conversations")
}
func (s *Store) messagesCol(tid, cid string) *firestore.CollectionRef {
	return s.conversationsCol(tid).Doc(cid).Collection("messages")
}
func (s *Store) ordersCol(tid string) *firestore.CollectionRef {
	return s.tenantRef(tid).Collection("orders")
}
func (s *Store) templatesCol(tid string) *firestore.CollectionRef {
	return s.tenantRef(tid).Collection("templates")
}
func (s *Store) automationRef(tid string) *firestore.DocumentRef {
	return s.tenantRef(tid).Collection("automations").Doc("config")
}

func isNotFound(err error) bool { return status.Code(err) == codes.NotFound }

// --- Tenants ---

func (s *Store) GetTenant(ctx context.Context, tenantID string) (*domain.Tenant, error) {
	snap, err := s.tenantRef(tenantID).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d tenantDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return tenantFromDoc(tenantID, d, s.tc)
}

func (s *Store) SaveTenant(ctx context.Context, t *domain.Tenant) error {
	d, err := tenantToDoc(t, s.tc)
	if err != nil {
		return err
	}
	batch := s.cli.Batch()
	batch.Set(s.tenantRef(t.ID), d)
	if t.WABA.PhoneNumberID != "" {
		batch.Set(s.phoneIndexRef(t.WABA.PhoneNumberID), phoneIndexDoc{TenantID: t.ID})
	}
	_, err = batch.Commit(ctx)
	return err
}

func (s *Store) TenantByPhoneNumberID(ctx context.Context, phoneNumberID string) (*domain.Tenant, error) {
	snap, err := s.phoneIndexRef(phoneNumberID).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var pi phoneIndexDoc
	if err := snap.DataTo(&pi); err != nil {
		return nil, err
	}
	return s.GetTenant(ctx, pi.TenantID)
}

// --- Users ---

func (s *Store) GetUserMapping(ctx context.Context, uid string) (*domain.UserMapping, error) {
	snap, err := s.userRef(uid).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d userDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return &domain.UserMapping{
		FirebaseUID: uid,
		TenantID:    d.TenantID,
		Role:        domain.Role(d.Role),
		Email:       d.Email,
	}, nil
}

func (s *Store) SaveUserMapping(ctx context.Context, m *domain.UserMapping) error {
	_, err := s.userRef(m.FirebaseUID).Set(ctx, userDoc{
		TenantID: m.TenantID, Role: string(m.Role), Email: m.Email,
	})
	return err
}

// --- Conversations ---

func (s *Store) GetConversation(ctx context.Context, tid, cid string) (*domain.Conversation, error) {
	snap, err := s.conversationsCol(tid).Doc(cid).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d conversationDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return conversationFromDoc(cid, tid, d), nil
}

func (s *Store) SaveConversation(ctx context.Context, c *domain.Conversation) error {
	_, err := s.conversationsCol(c.TenantID).Doc(c.ID).Set(ctx, conversationToDoc(c))
	return err
}

// --- Messages ---

// UpsertMessage uses Create so a redelivered webhook (same message id) is a
// no-op rather than overwriting a message that may already have status history.
func (s *Store) UpsertMessage(ctx context.Context, m *domain.Message) error {
	ref := s.messagesCol(m.TenantID, m.ConversationID).Doc(m.ID)
	_, err := ref.Create(ctx, messageToDoc(m))
	if err != nil && status.Code(err) == codes.AlreadyExists {
		return nil
	}
	return err
}

// UpdateMessageStatus advances delivery status inside a transaction; stale or
// duplicate updates that would move the status backward are dropped.
func (s *Store) UpdateMessageStatus(ctx context.Context, tid string, u domain.StatusUpdate) error {
	ref := s.messagesCol(tid, u.ConversationID).Doc(u.MessageID)
	return s.cli.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		var d messageDoc
		if err := snap.DataTo(&d); err != nil {
			return err
		}
		if !u.Status.Outranks(domain.DeliveryStatus(d.Status)) {
			return nil
		}
		d.Status = string(u.Status)
		d.StatusHistory = append(d.StatusHistory, statusEntryDoc{Status: string(u.Status), At: u.Timestamp})
		if u.ErrorCode != "" {
			d.ErrorCode = u.ErrorCode
		}
		return tx.Set(ref, d)
	})
}

func (s *Store) GetMessage(ctx context.Context, tid, cid, mid string) (*domain.Message, error) {
	snap, err := s.messagesCol(tid, cid).Doc(mid).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d messageDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return messageFromDoc(mid, tid, cid, d), nil
}

// --- Products ---

func (s *Store) ListProducts(ctx context.Context, tid string, limit int, cursor string) ([]domain.Product, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	q := s.productsCol(tid).OrderBy("createdAt", firestore.Desc)
	if cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, cursor); err == nil {
			q = q.Where("createdAt", "<", t)
		}
	}
	q = q.Limit(limit + 1)

	iter := q.Documents(ctx)
	defer iter.Stop()
	var products []domain.Product
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, "", err
		}
		var d productDoc
		if err := snap.DataTo(&d); err != nil {
			return nil, "", err
		}
		products = append(products, *productFromDoc(snap.Ref.ID, tid, d))
	}
	next := ""
	if len(products) > limit {
		next = products[limit-1].CreatedAt.Format(time.RFC3339Nano)
		products = products[:limit]
	}
	return products, next, nil
}

func (s *Store) GetProduct(ctx context.Context, tid, id string) (*domain.Product, error) {
	snap, err := s.productsCol(tid).Doc(id).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d productDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return productFromDoc(id, tid, d), nil
}

func (s *Store) SaveProduct(ctx context.Context, p *domain.Product) error {
	_, err := s.productsCol(p.TenantID).Doc(p.ID).Set(ctx, productToDoc(p))
	return err
}

func (s *Store) DeleteProduct(ctx context.Context, tid, id string) error {
	_, err := s.productsCol(tid).Doc(id).Delete(ctx)
	return err
}

// --- Orders ---

func (s *Store) ListOrders(ctx context.Context, tid, lifecycleFilter string, limit int, cursor string) ([]domain.Order, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	q := s.ordersCol(tid).Query
	if lifecycleFilter != "" {
		q = q.Where("lifecycle", "==", lifecycleFilter)
	}
	q = q.OrderBy("createdAt", firestore.Desc)
	if cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, cursor); err == nil {
			q = q.Where("createdAt", "<", t)
		}
	}
	q = q.Limit(limit + 1)

	iter := q.Documents(ctx)
	defer iter.Stop()
	var orders []domain.Order
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, "", err
		}
		var d orderDoc
		if err := snap.DataTo(&d); err != nil {
			return nil, "", err
		}
		orders = append(orders, *orderFromDoc(snap.Ref.ID, tid, d))
	}
	next := ""
	if len(orders) > limit {
		next = orders[limit-1].CreatedAt.Format(time.RFC3339Nano)
		orders = orders[:limit]
	}
	return orders, next, nil
}

func (s *Store) GetOrder(ctx context.Context, tid, id string) (*domain.Order, error) {
	snap, err := s.ordersCol(tid).Doc(id).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d orderDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return orderFromDoc(id, tid, d), nil
}

func (s *Store) SaveOrder(ctx context.Context, o *domain.Order) error {
	_, err := s.ordersCol(o.TenantID).Doc(o.ID).Set(ctx, orderToDoc(o))
	return err
}

// --- Templates ---

func (s *Store) ListTemplates(ctx context.Context, tid string) ([]domain.Template, error) {
	iter := s.templatesCol(tid).OrderBy("createdAt", firestore.Desc).Documents(ctx)
	defer iter.Stop()
	var out []domain.Template
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		var d templateDoc
		if err := snap.DataTo(&d); err != nil {
			return nil, err
		}
		out = append(out, *templateFromDoc(snap.Ref.ID, tid, d))
	}
	return out, nil
}

func (s *Store) GetTemplate(ctx context.Context, tid, id string) (*domain.Template, error) {
	snap, err := s.templatesCol(tid).Doc(id).Get(ctx)
	if isNotFound(err) {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d templateDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return templateFromDoc(id, tid, d), nil
}

func (s *Store) TemplateByPurpose(ctx context.Context, tid, purpose string) (*domain.Template, error) {
	iter := s.templatesCol(tid).Where("purpose", "==", purpose).Limit(20).Documents(ctx)
	defer iter.Stop()
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		var d templateDoc
		if err := snap.DataTo(&d); err != nil {
			return nil, err
		}
		t := templateFromDoc(snap.Ref.ID, tid, d)
		if t.IsUsable() {
			return t, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (s *Store) SaveTemplate(ctx context.Context, t *domain.Template) error {
	_, err := s.templatesCol(t.TenantID).Doc(t.ID).Set(ctx, templateToDoc(t))
	return err
}

// --- Automation ---

func (s *Store) GetAutomationConfig(ctx context.Context, tid string) (*domain.AutomationConfig, error) {
	snap, err := s.automationRef(tid).Get(ctx)
	if isNotFound(err) {
		def := domain.DefaultAutomationConfig(tid)
		return &def, nil
	}
	if err != nil {
		return nil, err
	}
	var d automationsDoc
	if err := snap.DataTo(&d); err != nil {
		return nil, err
	}
	return automationsFromDoc(tid, d), nil
}

func (s *Store) SaveAutomationConfig(ctx context.Context, cfg *domain.AutomationConfig) error {
	_, err := s.automationRef(cfg.TenantID).Set(ctx, automationsToDoc(cfg))
	return err
}
