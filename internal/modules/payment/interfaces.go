package payment

import (
	"context"
	"database/sql"
	"mekoko/internal/domain"
	provider "mekoko/internal/providers/payment"
)

type UserService interface {
	GetProfile(ctx context.Context, pid string) (*domain.User, error)
}

type OrderService interface {
	// GetOrderByPublicIDForUser returns ErrOrderNotFound for an order the
	// user does not own.
	GetOrderByPublicIDForUser(ctx context.Context, userPublicID, orderPublicID string) (*domain.Order, error)
	// ApplyPaymentResult records a verified payment result on the order,
	// inside tx, so it commits or rolls back with the payment row.
	// "success" marks it paid, taking its stock again if it had expired.
	// "failed" leaves it pending so the customer can retry until it expires.
	// needsRefund reports a successful payment the order can't take (already
	// paid, cancelled, or sold out after expiring); the caller refunds it.
	ApplyPaymentResult(ctx context.Context, tx *sql.Tx, orderID int64, status string) (needsRefund bool, err error)
	// CancelOrder cancels the order inside tx and puts its stock back,
	// returning the order's id. The caller refunds its payments.
	CancelOrder(ctx context.Context, tx *sql.Tx, orderPublicID, reason string) (int64, error)
}

// PaystackProvider is the subset of the Paystack client this module depends
// on, defined here (not in the provider package) so this package can be
// tested against a fake without pulling in real HTTP calls.
type PaystackProvider interface {
	InitializeTransaction(ctx context.Context, amount int64, email, reference, callbackURL string) (*provider.InitializeTransactionResponse, error)
	VerifyTransaction(ctx context.Context, reference string) (*provider.VerifyTransactionResponse, error)
	ValidateSignature(ctx context.Context, signature string, body []byte) bool
	CreateRefund(ctx context.Context, reference string, amount int64, currency, merchantNote string) (*provider.RefundResponse, error)
	FetchRefund(ctx context.Context, refundID int64) (*provider.RefundResponse, error)
}
