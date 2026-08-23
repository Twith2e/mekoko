package payment

import (
	"context"
	"database/sql"
	"errors"
	"log"

	appErr "mekoko/internal/errors"

	"github.com/google/uuid"
)

type Service struct {
	repo          *Repository
	db            *sql.DB
	userService   UserService
	orderService  OrderService
	paystack      PaystackProvider
	clientBaseURL string
}

func NewService(repo *Repository, db *sql.DB, userService UserService, orderService OrderService, paystack PaystackProvider, clientBaseURL string) *Service {
	return &Service{
		repo:          repo,
		db:            db,
		userService:   userService,
		orderService:  orderService,
		paystack:      paystack,
		clientBaseURL: clientBaseURL,
	}
}

func (s *Service) InitializeTransaction(ctx context.Context, payload InitializeTransactionRequest, userPublicID string) (*InitializeTransactionResponse, error) {
	user, err := s.userService.GetProfile(ctx, userPublicID)
	if err != nil {
		return nil, err
	}

	order, err := s.orderService.GetOrderByPublicID(ctx, payload.OrderPublicID)
	if err != nil {
		return nil, err
	}

	if order.PaymentStatus == "success" {
		return nil, appErr.ErrOrderAlreadyPaid
	}

	// The amount to charge always comes from the order itself, never the
	// client — a client-supplied amount would let a caller pay less than the
	// order actually costs and still have it marked paid.
	amount := order.TotalAmount
	if amount <= 0 {
		return nil, appErr.ErrInvalidAmount
	}

	// Idempotent replay: retrying with the same idempotency key for the same
	// order returns the original attempt instead of calling Paystack (and
	// creating a duplicate payment row) again.
	existing, err := s.repo.FindPaymentByIdempotencyKey(ctx, order.ID, payload.IdempotencyKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("failed to check for existing payment for order %s: %v", order.PublicID, err)
		return nil, appErr.ErrFindingPayment
	}
	if existing != nil {
		return &InitializeTransactionResponse{
			AuthorizationURL: existing.AuthorizationURL,
			Reference:        existing.ProviderReference,
		}, nil
	}

	// Server-constructed, never client-supplied: letting a caller dictate the
	// redirect target would be an open-redirect vector on a page a real
	// payment just completed on.
	callbackURL := s.clientBaseURL + "/checkout/complete"

	result, err := s.paystack.InitializeTransaction(ctx, amount, user.Email, callbackURL)
	if err != nil {
		log.Printf("paystack initialize failed for order %s: %v", order.PublicID, err)
		return nil, err
	}

	if err := s.repo.CreatePayment(ctx, CreatePaymentParams{
		PublicID:          uuid.NewString(),
		OrderID:           order.ID,
		Provider:          "paystack",
		ProviderReference: result.Data.Reference,
		AuthorizationURL:  result.Data.AuthorizationURL,
		IdempotencyKey:    payload.IdempotencyKey,
		Amount:            amount,
		Currency:          order.Currency,
	}); err != nil {
		log.Printf("failed to persist payment record for order %s: %v", order.PublicID, err)
		return nil, appErr.ErrCreatingPayment
	}

	return &InitializeTransactionResponse{
		AuthorizationURL: result.Data.AuthorizationURL,
		AccessCode:       result.Data.AccessCode,
		Reference:        result.Data.Reference,
	}, nil
}
