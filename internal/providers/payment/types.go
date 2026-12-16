package payment

import (
	"encoding/json"
	"time"
)

type PaystackChannel string

const (
	PaystackChannelCard         PaystackChannel = "card"
	PaystackChannelBank         PaystackChannel = "bank"
	PaystackChannelMobileMoney  PaystackChannel = "mobile_money"
	PaystackChannelApplePay     PaystackChannel = "apple_pay"
	PaystackChannelUSSD         PaystackChannel = "ussd"
	PaystackChannelQR           PaystackChannel = "qr"
	PaystackChannelBankTransfer PaystackChannel = "bank_transfer"
	PaystackChannelEFT          PaystackChannel = "eft"
	PaystackChannelCapitecPay   PaystackChannel = "capitec_pay"
	PaystackChannelPayattitude  PaystackChannel = "payattitude"
)

type PaymentStatus string

const (
	PaymentStatusSuccess    PaymentStatus = "success"
	PaymentStatusFailed     PaymentStatus = "failed"
	PaymentStatusOnging     PaymentStatus = "ongoing"
	PaymentStatusAbandoned  PaymentStatus = "abandoned"
	PaymentStatusPending    PaymentStatus = "pending"
	PaymentStatusProcessing PaymentStatus = "processing"
	PaymentStatusQueued     PaymentStatus = "queued"
	PaymentStatusReversed   PaymentStatus = "reversed"
)

func (p PaymentStatus) Message() string {
	switch p {
	case PaymentStatusSuccess:
		return "The transaction was successful"
	case PaymentStatusFailed:
		return "The transaction failed"
	case PaymentStatusOnging:
		return "The transaction is ongoing"
	case PaymentStatusAbandoned:
		return "The transaction was abandoned"
	case PaymentStatusPending:
		return "The transaction is pending"
	case PaymentStatusProcessing:
		return "The transaction is processing"
	case PaymentStatusQueued:
		return "The transaction is queued"
	case PaymentStatusReversed:
		return "The transaction is reversed"
	default:
		return string(p)
	}
}

type InitializeTransactionRequest struct {
	Amount      int64             `json:"amount"`
	Email       string            `json:"email"`
	Reference   string            `json:"reference,omitempty"`
	Channels    []PaystackChannel `json:"channels,omitempty"`
	CallbackURL string            `json:"callback_url,omitempty"`
}

type InitializeTransactionResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

type VerifyPaymentResponse struct {
	Status  bool              `json:"status"`
	Message string            `json:"message"`
	Data    VerifyPaymentData `json:"data"`
}

type VerifyPaymentData struct {
	ID                 int64                      `json:"id"`
	Domain             string                     `json:"domain"`
	Status             PaymentStatus              `json:"status"`
	Reference          string                     `json:"reference"`
	ReceiptNumber      json.RawMessage            `json:"receipt_number"`
	Amount             int64                      `json:"amount"`
	Message            *string                    `json:"message"`
	GatewayResponse    string                     `json:"gateway_response"`
	Created_At         time.Time                  `json:"created_at"`
	Channel            string                     `json:"channel"`
	Currency           string                     `json:"currency"`
	IPAddress          string                     `json:"ip_address"`
	Metadata           json.RawMessage            `json:"metadata"`
	Log                VerifyPaymentLog           `json:"log"`
	Fees               int64                      `json:"fees"`
	FeesSplit          any                        `json:"fees_split"`
	Authorization      VerifyPaymentAuthorization `json:"authorization"`
	Customer           VerifyPaymentCustomer      `json:"customer"`
	Plan               any                        `json:"plan"`
	Split              any                        `json:"split"`
	OrderID            *string                    `json:"order_id"`
	PaidAt             time.Time                  `json:"paid_at"`
	RequestedAmount    int64                      `json:"requested_amount"`
	POSTransactionData any                        `json:"post_transaction_data"`
	Source             *string                    `json:"source"`
	FeesBreakdown      any                        `json:"fees_breakdown"`
	Connect            any                        `json:"connect"`
	TransactionDate    time.Time                  `json:"transaction_date"`
	PlanObject         any                        `json:"plan_object"`
	Subaccount         any                        `json:"subaccount"`
}

type VerifyPaymentLog struct {
	StartTime int64    `json:"start_time"`
	TimeSpent int64    `json:"time_spent"`
	Attempts  int64    `json:"attempts"`
	Errors    int64    `json:"errors"`
	Success   bool     `json:"success"`
	Mobile    bool     `json:"mobile"`
	Input     []string `json:"input"`
	History   []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Time    int64  `json:"time"`
	} `json:"history"`
}

type VerifyPaymentAuthorization struct {
	AuthorizationCode string  `json:"authorization_code"`
	Bin               string  `json:"bin"`
	Last4             string  `json:"last4"`
	ExpMonth          string  `json:"exp_month"`
	ExpYear           string  `json:"exp_year"`
	Channel           string  `json:"channel"`
	CardType          string  `json:"card_type"`
	Bank              string  `json:"bank"`
	CountryCode       string  `json:"country_code"`
	Brand             string  `json:"brand"`
	Reusable          bool    `json:"reusable"`
	Signature         string  `json:"signature"`
	AccountName       *string `json:"account_name"`
}

type VerifyPaymentCustomer struct {
	ID                       int64   `json:"id"`
	FirstName                string  `json:"first_name"`
	LastName                 string  `json:"last_name"`
	Email                    string  `json:"email"`
	Phone                    *string `json:"phone"`
	Metadata                 any     `json:"metadata"`
	RiskAction               string  `json:"risk_action"`
	InternationalFormatPhone *string `json:"international_format_phone"`
}

type VerifyTransactionResponse struct {
	Status  bool                  `json:"status"`
	Message string                `json:"message"`
	Data    VerifyTransactionData `json:"data"`
}

type VerifyTransactionData struct {
	ID                 int64                          `json:"id"`
	Domain             string                         `json:"domain"`
	Status             string                         `json:"status"`
	Reference          string                         `json:"reference"`
	ReceiptNumber      json.RawMessage                `json:"receipt_number"`
	Amount             int64                          `json:"amount"`
	GatewayResponse    string                         `json:"gateway_response"`
	PaidAt             string                         `json:"paid_at"`
	CreatedAt          string                         `json:"created_at"`
	Channel            string                         `json:"channel"`
	Currency           string                         `json:"currency"`
	IPAddress          string                         `json:"ip_address"`
	Metadata           json.RawMessage                `json:"metadata"`
	Log                VerifyTransactionLog           `json:"log"`
	Fees               int64                          `json:"fees"`
	FeesSplit          any                            `json:"fees_split"`
	Authorization      VerifyTransactionAuthorization `json:"authorization"`
	Customer           VerifyTransactionCustomer      `json:"customer"`
	Plan               any                            `json:"plan"`
	Split              any                            `json:"split"`
	OrderID            *string                        `json:"order_id"`
	POSTransactionData any                            `json:"pos_transaction_data"`
	Source             *string                        `json:"source"`
	FeesBreakdown      any                            `json:"fees_breakdown"`
	Connect            any                            `json:"connect"`
	TransactionDate    time.Time                      `json:"transaction_date"`
	PlanObject         any                            `json:"plan_object"`
	SubAccount         any                            `json:"sub_account"`
}

type VerifyTransactionLog struct {
	Start_time int64 `json:"start_time"`
	Time_spent int64 `json:"time_spent"`
	Attempts   int64 `json:"attempts"`
	Errors     int64 `json:"errors"`
	Success    bool  `json:"success"`
	Mobile     bool  `json:"mobile"`
	Input      []any `json:"input"`
	History    []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Time    int64  `json:"time"`
	} `json:"history"`
}

type VerifyTransactionAuthorization struct {
	AuthorizationCode string  `json:"authorization_code"`
	Bin               string  `json:"bin"`
	Last4             string  `json:"last4"`
	ExpMonth          string  `json:"exp_month"`
	ExpYear           string  `json:"exp_year"`
	Channel           string  `json:"channel"`
	CardType          string  `json:"card_type"`
	Bank              string  `json:"bank"`
	CountryCode       string  `json:"country_code"`
	Brand             string  `json:"brand"`
	Reusable          bool    `json:"reusable"`
	Signature         string  `json:"signature"`
	AccountName       *string `json:"account_name"`
}

type VerifyTransactionCustomer struct {
	Id                       int64   `json:"id"`
	FirstName                *string `json:"first_name"`
	LastName                 *string `json:"last_name"`
	Email                    string  `json:"email"`
	CustomerCode             string  `json:"customer_code"`
	InternationalFormatPhone *string `json:"international_format_phone"`
}

// CreateRefundRequest is the body of POST /refund. Transaction is the
// reference of the transaction to refund; Amount is in the smallest
// currency unit (kobo) and cannot exceed the transaction amount.
type CreateRefundRequest struct {
	Transaction  string `json:"transaction"`
	Amount       int64  `json:"amount,omitempty"`
	Currency     string `json:"currency,omitempty"`
	CustomerNote string `json:"customer_note,omitempty"`
	MerchantNote string `json:"merchant_note,omitempty"`
}

// RefundData holds the only fields of a Paystack refund this app reads,
// so an unexpected change elsewhere in the reply can't break decoding.
// Status is one of pending, processing, processed, failed or
// needs-attention.
type RefundData struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

type RefundResponse struct {
	Status  bool       `json:"status"`
	Message string     `json:"message"`
	Data    RefundData `json:"data"`
}
