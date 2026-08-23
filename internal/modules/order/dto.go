package order

type CreateOrderRequest struct {
	Order         []Order `json:"order" binding:"required"`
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
