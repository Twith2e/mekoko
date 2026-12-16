package order

import "time"

type CreateOrderRequest struct {
	// dive is what makes the validator check each item's quantity; without
	// it the tags on Order are ignored and negative quantities get through.
	Order         []Order `json:"order" binding:"required,min=1,max=50,dive"`
	RecipientName string  `json:"recipient_name" binding:"required"`
	Phone         string  `json:"phone" binding:"required"`
	FirstAddress  string  `json:"first_address" binding:"required"`
	SecondAddress string  `json:"second_address"`
	City          string  `json:"city" binding:"required"`
	State         string  `json:"state" binding:"required"`
	PostalCode    string  `json:"postal_code" binding:"required"`
	Country       string  `json:"country" binding:"required"`
}

type Order struct {
	VariantID string `json:"variant_id" binding:"required"`
	Quantity  int64  `json:"quantity" binding:"required,gt=0,lte=20"`
}

type CreateOrderResponse struct {
	OrderID string `json:"order_id"`
}

type ListOrdersQuery struct {
	Page  int `form:"page" binding:"omitempty,min=1"`
	Limit int `form:"limit" binding:"omitempty,min=1,max=100"`
}

type OrderResponse struct {
	OrderID        string `json:"order_id"`
	Subtotal       int64  `json:"subtotal"`
	TotalAmount    int64  `json:"total_amount"`
	DeliveryFee    int64  `json:"delivery_fee"`
	DeliveryStatus string `json:"delivery_status"`
	PaymentStatus  string `json:"payment_status"`
	Currency       string `json:"currency"`
	RecipientName  string `json:"recipient_name"`
	Phone          string `json:"phone"`
	FirstAddress   string `json:"first_address"`
	SecondAddress  string `json:"second_address"`
	City           string `json:"city"`
	State          string `json:"state"`
	PostalCode     string `json:"postal_code"`
	Country        string `json:"country"`
}

// Admin order endpoints. Amounts are in kobo, like the customer order
// endpoints. Dates are YYYY-MM-DD in Nigerian time (WAT); both ends are
// inclusive.
type AdminListOrdersQuery struct {
	Page           int    `form:"page" binding:"omitempty,min=1"`
	Limit          int    `form:"limit" binding:"omitempty,min=1,max=100"`
	PaymentStatus  string `form:"payment_status" binding:"omitempty,oneof=pending failed success"`
	DeliveryStatus string `form:"delivery_status" binding:"omitempty,oneof=stitching yarn_ready in_transit delivered cancelled tangled"`
	From           string `form:"from" binding:"omitempty,datetime=2006-01-02"`
	To             string `form:"to" binding:"omitempty,datetime=2006-01-02"`
	// Search matches an exact order id, or part of the customer's email, the
	// recipient's name or the phone number.
	Search string `form:"search" binding:"omitempty,max=100"`
}

type UpdateDeliveryStatusRequest struct {
	DeliveryStatus string `json:"delivery_status" binding:"required,oneof=stitching yarn_ready in_transit delivered tangled"`
}

type AdminOrderSummaryResponse struct {
	OrderID        string     `json:"order_id"`
	OrderedAt      *time.Time `json:"ordered_at"`
	PaymentStatus  string     `json:"payment_status"`
	DeliveryStatus string     `json:"delivery_status"`
	TotalAmount    int64      `json:"total_amount"`
	Currency       string     `json:"currency"`
	ItemCount      int64      `json:"item_count"`
	CustomerName   string     `json:"customer_name"`
	CustomerEmail  string     `json:"customer_email"`
	RecipientName  string     `json:"recipient_name"`
	Phone          string     `json:"phone"`
	City           string     `json:"city"`
	State          string     `json:"state"`
}

type AdminOrderItemResponse struct {
	ItemID      string `json:"item_id"`
	ProductID   string `json:"product_id"`
	VariantID   string `json:"variant_id"`
	ProductName string `json:"product_name"`
	Color       string `json:"color"`
	Size        string `json:"size"`
	ImageURL    string `json:"image_url"`
	Quantity    int64  `json:"quantity"`
	UnitPrice   int64  `json:"unit_price"`
	TotalPrice  int64  `json:"total_price"`
}

type AdminOrderPaymentResponse struct {
	Reference string     `json:"reference"`
	Status    string     `json:"status"`
	Amount    int64      `json:"amount"`
	Currency  string     `json:"currency"`
	PaidAt    *time.Time `json:"paid_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type AdminOrderDetailResponse struct {
	AdminOrderSummaryResponse
	Subtotal       int64                       `json:"subtotal"`
	DeliveryFee    int64                       `json:"delivery_fee"`
	DiscountAmount int64                       `json:"discount_amount"`
	FirstAddress   string                      `json:"first_address"`
	SecondAddress  string                      `json:"second_address"`
	PostalCode     string                      `json:"postal_code"`
	Country        string                      `json:"country"`
	DeliveredAt    *time.Time                  `json:"delivered_at"`
	CancelledAt    *time.Time                  `json:"cancelled_at"`
	CancelReason   string                      `json:"cancel_reason"`
	Items          []AdminOrderItemResponse    `json:"items"`
	Payments       []AdminOrderPaymentResponse `json:"payments"`
	Refunds        []AdminOrderRefundResponse  `json:"refunds"`
}

// AdminOrderRefundResponse is one refund. Status is requested, pending,
// processed, failed (retry it) or needs_attention (finish it in the
// Paystack dashboard). LastError says why the last attempt failed.
type AdminOrderRefundResponse struct {
	RefundID         string     `json:"refund_id"`
	PaymentReference string     `json:"payment_reference"`
	Amount           int64      `json:"amount"`
	Currency         string     `json:"currency"`
	Status           string     `json:"status"`
	Reason           string     `json:"reason"`
	LastError        string     `json:"last_error,omitempty"`
	ProcessedAt      *time.Time `json:"processed_at"`
	CreatedAt        time.Time  `json:"created_at"`
}
