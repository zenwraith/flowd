package domain

import "time"

// OrderLifecycle is the delivery lifecycle state of an order.
type OrderLifecycle string

const (
	OrderPlaced         OrderLifecycle = "placed"
	OrderPacked         OrderLifecycle = "packed"
	OrderShipped        OrderLifecycle = "shipped"
	OrderOutForDelivery OrderLifecycle = "out_for_delivery"
	OrderDelivered      OrderLifecycle = "delivered"
	OrderCancelled      OrderLifecycle = "cancelled"
)

// orderTransitions defines the legal lifecycle state machine (architecture §8).
var orderTransitions = map[OrderLifecycle][]OrderLifecycle{
	OrderPlaced:         {OrderPacked, OrderCancelled},
	OrderPacked:         {OrderShipped, OrderCancelled},
	OrderShipped:        {OrderOutForDelivery, OrderCancelled},
	OrderOutForDelivery: {OrderDelivered, OrderCancelled},
	OrderDelivered:      {},
	OrderCancelled:      {},
}

// CanTransitionTo reports whether moving to next is a legal lifecycle step.
func (l OrderLifecycle) CanTransitionTo(next OrderLifecycle) bool {
	for _, allowed := range orderTransitions[l] {
		if allowed == next {
			return true
		}
	}
	return false
}

// PaymentMethod is how the customer pays for an order.
type PaymentMethod string

const (
	PaymentCOD    PaymentMethod = "cod"
	PaymentOnline PaymentMethod = "online"
)

// PaymentStatus is the settlement state of an order's payment.
type PaymentStatus string

const (
	PayPending PaymentStatus = "pending"
	PayPaid    PaymentStatus = "paid"
	PayFailed  PaymentStatus = "failed"
)

// OrderItem is one line in an order.
type OrderItem struct {
	ProductID      string
	Name           string
	Qty            int
	UnitPriceMinor int64
}

// LineTotalMinor returns the item's total price in minor units.
func (i OrderItem) LineTotalMinor() int64 { return i.UnitPriceMinor * int64(i.Qty) }

// Address is a delivery address.
type Address struct {
	Line1    string
	Line2    string
	City     string
	State    string
	Pincode  string
	Landmark string
}

// Order is a customer order captured through the guided chat flow.
type Order struct {
	ID               string
	TenantID         string
	ConversationID   string
	CustomerWaID     string
	Items            []OrderItem
	TotalMinor       int64
	Address          Address
	PaymentMethod    PaymentMethod
	PaymentStatus    PaymentStatus
	Lifecycle        OrderLifecycle
	LifecycleHistory []LifecycleEntry
	TrackingURL      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// LifecycleEntry records one lifecycle transition.
type LifecycleEntry struct {
	State OrderLifecycle
	At    time.Time
	ByUID string
}

// ComputeTotalMinor sums the order's line items.
func (o Order) ComputeTotalMinor() int64 {
	var sum int64
	for _, it := range o.Items {
		sum += it.LineTotalMinor()
	}
	return sum
}
