package order

import (
	"mekoko/internal/domain"
	"time"
)

type DeliveryStatus string

const (
	DeliveryStatusStitching DeliveryStatus = "stitching"
	DeliveryStatusYarnReady DeliveryStatus = "yarn_ready"
	DeliveryStatusInTransit DeliveryStatus = "in_transit"
	DeliveryStatusDelivered DeliveryStatus = "delivered"
	DeliveryStatusUnraveled DeliveryStatus = "cancelled"
	DeliveryStatusTangled   DeliveryStatus = "tangled"
)

type PaymentStatus string

const (
	PaymentStatusPending PaymentStatus = "pending"
	PaymentStatusFailed  PaymentStatus = "failed"
	PaymentStatusSuccess PaymentStatus = "success"
)

type NewOrderDetails struct {
	ProductID          int64
	VariantID          int64
	VariantPublicID    string
	Quantity           int64
	BasePrice          int64 // kobo
	UnitPrice          int64 // kobo, after discount
	DiscountPercentage int
	StockQuantity      int64
	ProductName        string
}

type CreateOrder struct {
	OrderPublicID  string
	UserID         int64
	Subtotal       int64
	TotalAmount    int64
	DeliveryFee    int64
	Currency       string
	DeliveryStatus DeliveryStatus
	PaymentStatus  PaymentStatus
	RecipientName  string
	Phone          string
	FirstAddress   string
	SecondAddress  string
	City           string
	State          string
	PostalCode     string
	Country        string
	DiscountAmount int64
	OrderedAt      time.Time
}

// AdminOrderFilter narrows the admin order list. Empty fields don't filter.
// From is inclusive and To is exclusive.
type AdminOrderFilter struct {
	PaymentStatus  string
	DeliveryStatus string
	Search         string
	From           *time.Time
	To             *time.Time
}

// AdminOrder is an order with the customer who placed it.
type AdminOrder struct {
	Order         domain.Order
	CustomerEmail string
	CustomerName  string
	ItemCount     int64
	// CancelledAt and CancelReason are set when an admin cancelled the
	// order; an order that expired unpaid has neither.
	CancelledAt  *time.Time
	CancelReason string
}

// AdminOrderItem is one line of an order. Prices are in kobo.
type AdminOrderItem struct {
	ItemID          string
	ProductName     string
	ProductPublicID string
	VariantPublicID string
	Color           string
	Size            string
	ImageURL        string
	Quantity        int64
	UnitPrice       int64
	TotalPrice      int64
}

// AdminOrderPayment is one payment attempt on an order. Amount is in kobo.
type AdminOrderPayment struct {
	Reference string
	Status    string
	Amount    int64
	Currency  string
	PaidAt    *time.Time
	CreatedAt time.Time
}

// AdminOrderRefund is one refund of a payment on an order. Amount is in kobo.
type AdminOrderRefund struct {
	RefundID         string
	PaymentReference string
	Amount           int64
	Currency         string
	Status           string
	Reason           string
	LastError        string
	ProcessedAt      *time.Time
	CreatedAt        time.Time
}
