package payment

import "time"

type InitializeTransactionRequest struct {
	OrderPublicID  string `json:"order_public_id" binding:"required,uuid4"`
	Email          string `json:"email" binding:"required,email"`
	IdempotencyKey string `json:"idempotency_key" binding:"required,uuid4"`
}

type InitializeTransactionResponse struct {
	AuthorizationURL string `json:"authorization_url"`
	AccessCode       string `json:"access_code"`
	Reference        string `json:"reference"`
}

type VerifyTransactionStatusResponse struct {
	PaymentStatus string `json:"payment_status"`
}

type PaystackEnvelope struct {
	Event string `json:"event"`
}

// PaystackRefundEvent is the part of a refund.* webhook this app reads.
type PaystackRefundEvent struct {
	Event string `json:"event"`
	Data  struct {
		TransactionReference string `json:"transaction_reference"`
	} `json:"data"`
}

// CancelOrderRequest is the body of the admin cancel endpoint. The reason is
// kept on the order and sent to Paystack as the refund's merchant note.
type CancelOrderRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=500"`
}

// RefundResponse is one refund in the admin cancel and retry responses.
// Amount is in kobo.
type RefundResponse struct {
	RefundID         string `json:"refund_id"`
	PaymentReference string `json:"payment_reference"`
	Amount           int64  `json:"amount"`
	Currency         string `json:"currency"`
	Status           string `json:"status"`
	LastError        string `json:"last_error,omitempty"`
}

type CancelOrderResponse struct {
	OrderID string           `json:"order_id"`
	Refunds []RefundResponse `json:"refunds"`
}

type PaystackTransactionEvent struct {
	Event string                  `json:"event"`
	Data  PaystackTransactionData `json:"data"`
}

type PaystackTransactionLog struct {
	TimeSpent      int     `json:"time_spent"`
	Attempts       int     `json:"attempts"`
	Authentication string  `json:"authentication"`
	Errors         int     `json:"errors"`
	Success        bool    `json:"success"`
	Mobile         bool    `json:"mobile"`
	Input          []any   `json:"input"`
	Channel        *string `json:"channel"`
	History        []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Time    int    `json:"time"`
	} `json:"history"`
}

type PaystackTransactionCustomer struct {
	ID           string  `json:"id"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	Email        string  `json:"email"`
	CustomerCode string  `json:"customer_code"`
	Phone        *string `json:"phone"`
	Metadata     any     `json:"metadata"`
	RiskAction   string  `json:"risk_action"`
}

type PaystackTransactionAuthorization struct {
	AuthorizationCode string `json:"authorization_code"`
	BIN               string `json:"bin"`
	Last4             string `json:"last4"`
	ExpMonth          string `json:"exp_month"`
	ExpYear           string `json:"exp_year"`
	CardType          string `json:"card_type"`
	Bank              string `json:"bank"`
	CountryCode       string `json:"country_code"`
	Brand             string `json:"brand"`
	AccountName       string `json:"account_name"`
}

type PaystackTransactionData struct {
	ID              int                               `json:"id"`
	Domain          string                            `json:"domain"`
	Status          string                            `json:"status"`
	Reference       string                            `json:"reference"`
	Amount          int64                             `json:"amount"`
	Message         *string                           `json:"message"`
	GatewayResponse string                            `json:"gateway_response"`
	PaidAt          time.Time                         `json:"paid_at"`
	CreatedAt       time.Time                         `json:"created_at"`
	Channel         string                            `json:"channel"`
	Currency        string                            `json:"currency"`
	IPAddress       string                            `json:"ip_address"`
	Metadata        any                               `json:"metadata"`
	Log             *PaystackTransactionLog           `json:"log"`
	Fees            *int64                            `json:"fees"`
	Customer        *PaystackTransactionCustomer      `json:"customer"`
	Authorization   *PaystackTransactionAuthorization `json:"authorization"`
	Plan            any                               `json:"plan"`
}
