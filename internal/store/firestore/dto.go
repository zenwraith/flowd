package firestore

import (
	"time"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Firestore DTOs. Field names are tagged camelCase so the Flutter dashboard
// (which reads message/conversation/order lists directly from Firestore) sees
// the same shape documented in docs/02-data-model.md.

type tenantDoc struct {
	DisplayName    string    `firestore:"displayName"`
	Status         string    `firestore:"status"`
	WABA           wabaDoc   `firestore:"waba"`
	BillingEnabled bool      `firestore:"billingEnabled"`
	CreatedAt      time.Time `firestore:"createdAt"`
	UpdatedAt      time.Time `firestore:"updatedAt"`
}

type wabaDoc struct {
	WABAID             string `firestore:"wabaId"`
	PhoneNumberID      string `firestore:"phoneNumberId"`
	DisplayPhoneNumber string `firestore:"displayPhoneNumber"`
	AccessTokenEnc     []byte `firestore:"accessTokenEnc"`
	CatalogID          string `firestore:"catalogId"`
}

type phoneIndexDoc struct {
	TenantID string `firestore:"tenantId"`
}

type userDoc struct {
	TenantID string `firestore:"tenantId"`
	Role     string `firestore:"role"`
	Email    string `firestore:"email"`
}

type productDoc struct {
	Name        string    `firestore:"name"`
	Description string    `firestore:"description"`
	PriceMinor  int64     `firestore:"priceMinor"`
	Currency    string    `firestore:"currency"`
	Stock       int       `firestore:"stock"`
	ImageURLs   []string  `firestore:"imageUrls"`
	RetailerID  string    `firestore:"retailerId"`
	MetaItemID  string    `firestore:"metaItemId"`
	SyncState   string    `firestore:"syncState"`
	SyncError   string    `firestore:"syncError"`
	CreatedAt   time.Time `firestore:"createdAt"`
	UpdatedAt   time.Time `firestore:"updatedAt"`
}

type conversationDoc struct {
	CustomerWaID       string         `firestore:"customerWaId"`
	CustomerName       string         `firestore:"customerName"`
	LastMessagePreview string         `firestore:"lastMessagePreview"`
	LastMessageAt      time.Time      `firestore:"lastMessageAt"`
	LastInboundAt      time.Time      `firestore:"lastInboundAt"`
	UnreadCount        int            `firestore:"unreadCount"`
	FlowState          string         `firestore:"flowState"`
	FlowContext        map[string]any `firestore:"flowContext"`
	AssignedAgentUID   string         `firestore:"assignedAgentUid"`
	AutoReplyPaused    bool           `firestore:"autoReplyPaused"`
	CreatedAt          time.Time      `firestore:"createdAt"`
	UpdatedAt          time.Time      `firestore:"updatedAt"`
}

type messageDoc struct {
	Direction      string           `firestore:"direction"`
	Sender         string           `firestore:"sender"`
	Type           string           `firestore:"type"`
	Text           string           `firestore:"text"`
	MediaURL       string           `firestore:"mediaUrl"`
	TemplateName   string           `firestore:"templateName"`
	Status         string           `firestore:"status"`
	StatusHistory  []statusEntryDoc `firestore:"statusHistory"`
	ErrorCode      string           `firestore:"errorCode"`
	IdempotencyKey string           `firestore:"idempotencyKey"`
	CreatedAt      time.Time        `firestore:"createdAt"`
}

type statusEntryDoc struct {
	Status string    `firestore:"status"`
	At     time.Time `firestore:"at"`
}

type orderDoc struct {
	ConversationID   string              `firestore:"conversationId"`
	CustomerWaID     string              `firestore:"customerWaId"`
	Items            []orderItemDoc      `firestore:"items"`
	TotalMinor       int64               `firestore:"totalMinor"`
	Address          addressDoc          `firestore:"address"`
	PaymentMethod    string              `firestore:"paymentMethod"`
	PaymentStatus    string              `firestore:"paymentStatus"`
	Lifecycle        string              `firestore:"lifecycle"`
	LifecycleHistory []lifecycleEntryDoc `firestore:"lifecycleHistory"`
	TrackingURL      string              `firestore:"trackingUrl"`
	CreatedAt        time.Time           `firestore:"createdAt"`
	UpdatedAt        time.Time           `firestore:"updatedAt"`
}

type orderItemDoc struct {
	ProductID      string `firestore:"productId"`
	Name           string `firestore:"name"`
	Qty            int    `firestore:"qty"`
	UnitPriceMinor int64  `firestore:"unitPriceMinor"`
}

type addressDoc struct {
	Line1    string `firestore:"line1"`
	Line2    string `firestore:"line2"`
	City     string `firestore:"city"`
	State    string `firestore:"state"`
	Pincode  string `firestore:"pincode"`
	Landmark string `firestore:"landmark"`
}

type lifecycleEntryDoc struct {
	State string    `firestore:"state"`
	At    time.Time `firestore:"at"`
	ByUID string    `firestore:"byUid"`
}

type templateDoc struct {
	Name           string    `firestore:"name"`
	Category       string    `firestore:"category"`
	Language       string    `firestore:"language"`
	BodyText       string    `firestore:"bodyText"`
	MetaTemplateID string    `firestore:"metaTemplateId"`
	ApprovalStatus string    `firestore:"approvalStatus"`
	Purpose        string    `firestore:"purpose"`
	CreatedAt      time.Time `firestore:"createdAt"`
	UpdatedAt      time.Time `firestore:"updatedAt"`
}

type automationsDoc struct {
	AutoReplyEnabled bool      `firestore:"autoReplyEnabled"`
	OrderFlowEnabled bool      `firestore:"orderFlowEnabled"`
	QnARules         []qnaDoc  `firestore:"qnaRules"`
	FallbackReply    string    `firestore:"fallbackReply"`
	UpdatedAt        time.Time `firestore:"updatedAt"`
}

type qnaDoc struct {
	ID        string   `firestore:"id"`
	Enabled   bool     `firestore:"enabled"`
	Keywords  []string `firestore:"keywords"`
	MatchType string   `firestore:"matchType"`
	ReplyText string   `firestore:"replyText"`
}

// --- DTO <-> domain conversions ---

func tenantToDoc(t *domain.Tenant, tc ports.TokenCrypto) (tenantDoc, error) {
	var enc []byte
	if t.WABA.AccessToken != "" {
		c, err := tc.Encrypt(t.WABA.AccessToken)
		if err != nil {
			return tenantDoc{}, err
		}
		enc = c
	}
	return tenantDoc{
		DisplayName: t.DisplayName,
		Status:      string(t.Status),
		WABA: wabaDoc{
			WABAID:             t.WABA.WABAID,
			PhoneNumberID:      t.WABA.PhoneNumberID,
			DisplayPhoneNumber: t.WABA.DisplayPhoneNumber,
			AccessTokenEnc:     enc,
			CatalogID:          t.WABA.CatalogID,
		},
		BillingEnabled: t.BillingEnabled,
		CreatedAt:      t.CreatedAt,
		UpdatedAt:      t.UpdatedAt,
	}, nil
}

func tenantFromDoc(id string, d tenantDoc, tc ports.TokenCrypto) (*domain.Tenant, error) {
	tok := ""
	if len(d.WABA.AccessTokenEnc) > 0 {
		p, err := tc.Decrypt(d.WABA.AccessTokenEnc)
		if err != nil {
			return nil, err
		}
		tok = p
	}
	return &domain.Tenant{
		ID:          id,
		DisplayName: d.DisplayName,
		Status:      domain.TenantStatus(d.Status),
		WABA: domain.WABA{
			WABAID:             d.WABA.WABAID,
			PhoneNumberID:      d.WABA.PhoneNumberID,
			DisplayPhoneNumber: d.WABA.DisplayPhoneNumber,
			AccessToken:        tok,
			CatalogID:          d.WABA.CatalogID,
		},
		BillingEnabled: d.BillingEnabled,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}, nil
}

func productToDoc(p *domain.Product) productDoc {
	return productDoc{
		Name: p.Name, Description: p.Description,
		PriceMinor: p.PriceMinor, Currency: p.Currency,
		Stock: p.Stock, ImageURLs: p.ImageURLs, RetailerID: p.RetailerID,
		MetaItemID: p.MetaItemID, SyncState: string(p.SyncState), SyncError: p.SyncError,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func productFromDoc(id, tid string, d productDoc) *domain.Product {
	return &domain.Product{
		ID: id, TenantID: tid,
		Name: d.Name, Description: d.Description,
		PriceMinor: d.PriceMinor, Currency: d.Currency,
		Stock: d.Stock, ImageURLs: d.ImageURLs, RetailerID: d.RetailerID,
		MetaItemID: d.MetaItemID, SyncState: domain.SyncState(d.SyncState), SyncError: d.SyncError,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func conversationToDoc(c *domain.Conversation) conversationDoc {
	return conversationDoc{
		CustomerWaID: c.CustomerWaID, CustomerName: c.CustomerName,
		LastMessagePreview: c.LastMessagePreview, LastMessageAt: c.LastMessageAt,
		LastInboundAt: c.LastInboundAt, UnreadCount: c.UnreadCount,
		FlowState: string(c.FlowState), FlowContext: c.FlowContext,
		AssignedAgentUID: c.AssignedAgentUID, AutoReplyPaused: c.AutoReplyPaused,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func conversationFromDoc(id, tid string, d conversationDoc) *domain.Conversation {
	return &domain.Conversation{
		ID: id, TenantID: tid,
		CustomerWaID: d.CustomerWaID, CustomerName: d.CustomerName,
		LastMessagePreview: d.LastMessagePreview, LastMessageAt: d.LastMessageAt,
		LastInboundAt: d.LastInboundAt, UnreadCount: d.UnreadCount,
		FlowState: domain.FlowState(d.FlowState), FlowContext: d.FlowContext,
		AssignedAgentUID: d.AssignedAgentUID, AutoReplyPaused: d.AutoReplyPaused,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func messageToDoc(m *domain.Message) messageDoc {
	hist := make([]statusEntryDoc, 0, len(m.StatusHistory))
	for _, e := range m.StatusHistory {
		hist = append(hist, statusEntryDoc{Status: string(e.Status), At: e.At})
	}
	return messageDoc{
		Direction: string(m.Direction), Sender: string(m.Sender),
		Type: string(m.Type), Text: m.Text, MediaURL: m.MediaURL,
		TemplateName: m.TemplateName, Status: string(m.Status),
		StatusHistory: hist, ErrorCode: m.ErrorCode, IdempotencyKey: m.IdempotencyKey,
		CreatedAt: m.CreatedAt,
	}
}

func messageFromDoc(id, tid, cid string, d messageDoc) *domain.Message {
	hist := make([]domain.StatusEntry, 0, len(d.StatusHistory))
	for _, e := range d.StatusHistory {
		hist = append(hist, domain.StatusEntry{Status: domain.DeliveryStatus(e.Status), At: e.At})
	}
	return &domain.Message{
		ID: id, TenantID: tid, ConversationID: cid,
		Direction: domain.Direction(d.Direction), Sender: domain.Sender(d.Sender),
		Type: domain.MessageType(d.Type), Text: d.Text, MediaURL: d.MediaURL,
		TemplateName: d.TemplateName, Status: domain.DeliveryStatus(d.Status),
		StatusHistory: hist, ErrorCode: d.ErrorCode, IdempotencyKey: d.IdempotencyKey,
		CreatedAt: d.CreatedAt,
	}
}

func orderToDoc(o *domain.Order) orderDoc {
	items := make([]orderItemDoc, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, orderItemDoc{
			ProductID: it.ProductID, Name: it.Name, Qty: it.Qty, UnitPriceMinor: it.UnitPriceMinor,
		})
	}
	hist := make([]lifecycleEntryDoc, 0, len(o.LifecycleHistory))
	for _, e := range o.LifecycleHistory {
		hist = append(hist, lifecycleEntryDoc{State: string(e.State), At: e.At, ByUID: e.ByUID})
	}
	return orderDoc{
		ConversationID: o.ConversationID, CustomerWaID: o.CustomerWaID,
		Items: items, TotalMinor: o.TotalMinor,
		Address: addressDoc{
			Line1: o.Address.Line1, Line2: o.Address.Line2, City: o.Address.City,
			State: o.Address.State, Pincode: o.Address.Pincode, Landmark: o.Address.Landmark,
		},
		PaymentMethod: string(o.PaymentMethod), PaymentStatus: string(o.PaymentStatus),
		Lifecycle: string(o.Lifecycle), LifecycleHistory: hist, TrackingURL: o.TrackingURL,
		CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
}

func orderFromDoc(id, tid string, d orderDoc) *domain.Order {
	items := make([]domain.OrderItem, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, domain.OrderItem{
			ProductID: it.ProductID, Name: it.Name, Qty: it.Qty, UnitPriceMinor: it.UnitPriceMinor,
		})
	}
	hist := make([]domain.LifecycleEntry, 0, len(d.LifecycleHistory))
	for _, e := range d.LifecycleHistory {
		hist = append(hist, domain.LifecycleEntry{State: domain.OrderLifecycle(e.State), At: e.At, ByUID: e.ByUID})
	}
	return &domain.Order{
		ID: id, TenantID: tid,
		ConversationID: d.ConversationID, CustomerWaID: d.CustomerWaID,
		Items: items, TotalMinor: d.TotalMinor,
		Address: domain.Address{
			Line1: d.Address.Line1, Line2: d.Address.Line2, City: d.Address.City,
			State: d.Address.State, Pincode: d.Address.Pincode, Landmark: d.Address.Landmark,
		},
		PaymentMethod: domain.PaymentMethod(d.PaymentMethod), PaymentStatus: domain.PaymentStatus(d.PaymentStatus),
		Lifecycle: domain.OrderLifecycle(d.Lifecycle), LifecycleHistory: hist, TrackingURL: d.TrackingURL,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func templateToDoc(t *domain.Template) templateDoc {
	return templateDoc{
		Name: t.Name, Category: string(t.Category), Language: t.Language,
		BodyText: t.BodyText, MetaTemplateID: t.MetaTemplateID,
		ApprovalStatus: string(t.ApprovalStatus), Purpose: t.Purpose,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func templateFromDoc(id, tid string, d templateDoc) *domain.Template {
	return &domain.Template{
		ID: id, TenantID: tid,
		Name: d.Name, Category: domain.TemplateCategory(d.Category), Language: d.Language,
		BodyText: d.BodyText, MetaTemplateID: d.MetaTemplateID,
		ApprovalStatus: domain.ApprovalStatus(d.ApprovalStatus), Purpose: d.Purpose,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func automationsToDoc(c *domain.AutomationConfig) automationsDoc {
	rules := make([]qnaDoc, 0, len(c.QnARules))
	for _, r := range c.QnARules {
		rules = append(rules, qnaDoc{
			ID: r.ID, Enabled: r.Enabled, Keywords: r.Keywords,
			MatchType: string(r.MatchType), ReplyText: r.ReplyText,
		})
	}
	return automationsDoc{
		AutoReplyEnabled: c.AutoReplyEnabled, OrderFlowEnabled: c.OrderFlowEnabled,
		QnARules: rules, FallbackReply: c.FallbackReply, UpdatedAt: time.Now().UTC(),
	}
}

func automationsFromDoc(tid string, d automationsDoc) *domain.AutomationConfig {
	rules := make([]domain.QnARule, 0, len(d.QnARules))
	for _, r := range d.QnARules {
		rules = append(rules, domain.QnARule{
			ID: r.ID, Enabled: r.Enabled, Keywords: r.Keywords,
			MatchType: domain.MatchType(r.MatchType), ReplyText: r.ReplyText,
		})
	}
	return &domain.AutomationConfig{
		TenantID: tid, AutoReplyEnabled: d.AutoReplyEnabled, OrderFlowEnabled: d.OrderFlowEnabled,
		QnARules: rules, FallbackReply: d.FallbackReply,
	}
}
