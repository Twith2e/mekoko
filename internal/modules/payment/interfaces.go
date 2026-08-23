package payment

import (
	"context"
	"mekoko/internal/domain"
	provider "mekoko/internal/providers/payment"
)

type UserService interface {
	GetProfile(ctx context.Context, pid string) (*domain.User, error)
}

type OrderService interface {
	GetOrderByPublicID(ctx context.Context, publicID string) (*domain.Order, error)
	// UpdatePaymentStatus atomically transitions an order away from "pending"
	// payment status. Returns false (no error) if the order was already
	// finalized by another trigger (webhook, verify endpoint, reconciliation
	// job) — callers should treat that as a no-op, not a failure.
	UpdatePaymentStatus(ctx context.Context, orderID int64, status string) (bool, error)
}

// PaystackProvider is the subset of the Paystack client this module depends
// on, defined here (not in the provider package) so this package can be
// tested against a fake without pulling in real HTTP calls.
type PaystackProvider interface {
	InitializeTransaction(ctx context.Context, amount int64, email, callbackURL string) (*provider.InitializeTransactionResponse, error)
	VerifyTransaction(ctx context.Context, reference string) (*provider.VerifyTransactionResponse, error)
	ValidateSignature(ctx context.Context, signature string, body []byte) bool
}
