package payment

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"mekoko/internal/orderemail"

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
	mailer        *orderemail.Mailer
}

func NewService(repo *Repository, db *sql.DB, userService UserService, orderService OrderService, paystack PaystackProvider, clientBaseURL string, mailer *orderemail.Mailer) *Service {
	return &Service{
		repo:          repo,
		db:            db,
		userService:   userService,
		orderService:  orderService,
		paystack:      paystack,
		clientBaseURL: clientBaseURL,
		mailer:        mailer,
	}
}

func (s *Service) InitializeTransaction(ctx context.Context, payload InitializeTransactionRequest, userPublicID string) (*InitializeTransactionResponse, error) {
	user, err := s.userService.GetProfile(ctx, userPublicID)
	if err != nil {
		return nil, err
	}

	// Scoped to the caller: someone else's order is reported as not found.
	order, err := s.orderService.GetOrderByPublicIDForUser(ctx, userPublicID, payload.OrderPublicID)
	if err != nil {
		return nil, err
	}

	switch order.PaymentStatus {
	case "pending":
	case "success":
		return nil, appErr.ErrOrderAlreadyPaid
	default:
		// Expired: its stock has gone back on sale, so it can't be paid for.
		return nil, appErr.ErrOrderExpired
	}

	// The amount to charge always comes from the order itself, never the
	// client — a client-supplied amount would let a caller pay less than the
	// order actually costs and still have it marked paid.
	amount := order.TotalAmount
	if amount <= 0 {
		return nil, appErr.ErrInvalidAmount
	}

	// Idempotent replay: retrying with the same idempotency key for the same
	// order returns the original attempt instead of calling Paystack again.
	if existing, err := s.findExistingAttempt(ctx, order.ID, payload.IdempotencyKey); existing != nil || err != nil {
		return existingAttemptResponse(existing, err)
	}

	reference := uuid.NewString()

	// Record the attempt before Paystack hears of it. Then every Paystack
	// transaction has a row here for the webhook, the verify endpoint and
	// reconciliation to find, even if this request dies halfway. The
	// payments_one_pending_per_order index means a second tab or a
	// double-click cannot open a second charge for the same order.
	if err := s.repo.CreatePayment(ctx, CreatePaymentParams{
		PublicID:          uuid.NewString(),
		OrderID:           order.ID,
		Provider:          "paystack",
		ProviderReference: reference,
		IdempotencyKey:    payload.IdempotencyKey,
		Amount:            amount,
		Currency:          order.Currency,
	}); err != nil {
		if isUniqueViolation(err) {
			// A concurrent request for this order got there first.
			return existingAttemptResponse(s.findExistingAttempt(ctx, order.ID, payload.IdempotencyKey))
		}
		return nil, appErr.ErrCreatingPayment
	}

	// Server-constructed, never client-supplied: letting a caller dictate the
	// redirect target would be an open-redirect vector on a page a real
	// payment just completed on.
	callbackURL := s.clientBaseURL + "/checkout/complete"

	result, err := s.paystack.InitializeTransaction(ctx, amount, user.Email, reference, callbackURL)
	if err != nil {
		log.Printf("paystack initialize failed for order %s: %v", order.PublicID, err)
		// Close the attempt so the customer can retry. If this fails too,
		// reconciliation closes it later (FailStalledSetups).
		if markErr := s.repo.MarkSetupFailed(ctx, reference); markErr != nil {
			log.Printf("failed to close payment attempt %s after initialize error: %v", reference, markErr)
		}
		return nil, err
	}

	if err := s.repo.SetAuthorizationURL(ctx, reference, result.Data.AuthorizationURL); err != nil {
		log.Printf("failed to store authorization URL for payment %s: %v", reference, err)
		return nil, appErr.ErrCreatingPayment
	}

	return &InitializeTransactionResponse{
		AuthorizationURL: result.Data.AuthorizationURL,
		AccessCode:       result.Data.AccessCode,
		Reference:        reference,
	}, nil
}

// findExistingAttempt returns the attempt to reuse instead of opening a new
// one: the one made with this idempotency key, or else the order's open
// attempt. It returns nil, nil when there is none.
func (s *Service) findExistingAttempt(ctx context.Context, orderID int64, idempotencyKey string) (*Payment, error) {
	existing, err := s.repo.FindPaymentByIdempotencyKey(ctx, orderID, idempotencyKey)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, appErr.ErrFindingPayment
	}

	pending, err := s.repo.FindPendingPaymentForOrder(ctx, orderID)
	if err == nil {
		return pending, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, appErr.ErrFindingPayment
	}

	return nil, nil
}

func existingAttemptResponse(p *Payment, err error) (*InitializeTransactionResponse, error) {
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, appErr.ErrCreatingPayment
	}
	if p.Status != "pending" {
		// The attempt for this idempotency key is finished; the client
		// must use a new key to try again.
		if p.Status == "success" {
			return nil, appErr.ErrOrderAlreadyPaid
		}
		return nil, appErr.ErrInvalidRequestBody
	}
	if p.AuthorizationURL == "" {
		// Another request is still waiting on Paystack for this attempt.
		return nil, appErr.ErrPaymentInProgress
	}

	return &InitializeTransactionResponse{
		AuthorizationURL: p.AuthorizationURL,
		Reference:        p.ProviderReference,
	}, nil
}

// VerifyTransactionForUser is the verify endpoint's entry point: it checks
// that the payment belongs to the caller before asking Paystack about it.
func (s *Service) VerifyTransactionForUser(ctx context.Context, userPublicID, reference string) (string, error) {
	owned, err := s.repo.PaymentBelongsToUser(ctx, reference, userPublicID)
	if err != nil {
		log.Printf("failed to check owner of payment %s: %v", reference, err)
		return "", appErr.ErrVerifyingTransaction
	}
	if !owned {
		return "", appErr.ErrPaymentNotFound
	}

	return s.VerifyAndFinalizeTransaction(ctx, reference)
}
