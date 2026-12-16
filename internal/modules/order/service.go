package order

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
	"mekoko/internal/orderemail"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	repo   *Repository
	db     *sql.DB
	mailer *orderemail.Mailer
}

func NewService(repo *Repository, db *sql.DB, mailer *orderemail.Mailer) *Service {
	return &Service{
		repo:   repo,
		db:     db,
		mailer: mailer,
	}
}

const (
	// deliveryFeeKobo is the flat delivery fee: ₦5,000.
	deliveryFeeKobo int64 = 5000 * 100
	// maxQuantityPerVariant caps one variant's quantity across an order,
	// after repeated lines are merged.
	maxQuantityPerVariant int64 = 20
)

// unitPriceAfterDiscount applies a product's percentage discount to its base
// price (both in kobo), rounding down. The cart uses the same formula in SQL.
func unitPriceAfterDiscount(basePrice int64, discountPercentage int) int64 {
	return basePrice * int64(100-discountPercentage) / 100
}

func (s *Service) CreateOrder(ctx context.Context, userPublicID string, payload CreateOrderRequest) (*domain.Order, error) {
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		log.Printf("Error finding user: %s\n", err)
		return nil, err
	}

	// Merge repeated variants. Quantities are re-checked here as well as in the
	// DTO: a negative quantity would lower the total and add stock back.
	quantities := make(map[string]int64, len(payload.Order))
	orderedVariants := make([]string, 0, len(payload.Order))
	for _, item := range payload.Order {
		if item.Quantity <= 0 {
			return nil, appErr.ErrInvalidRequestBody
		}
		if _, seen := quantities[item.VariantID]; !seen {
			orderedVariants = append(orderedVariants, item.VariantID)
		}
		quantities[item.VariantID] += item.Quantity
		if quantities[item.VariantID] > maxQuantityPerVariant {
			return nil, appErr.ErrInvalidRequestBody
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("Error starting transaction, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	defer tx.Rollback()

	txRepo := s.repo.WithTX(tx)

	// Prices and stock are read inside the transaction with the variant rows
	// locked, so the price charged and the stock taken are the ones in the
	// database at the same moment.
	products, err := txRepo.LockVariantsForOrder(ctx, orderedVariants)
	if err != nil {
		log.Printf("Error fetching products with variant id array, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	// Every requested variant must resolve to an active product row.
	// orderedVariants is already de-duplicated, so a count mismatch means at
	// least one variant doesn't exist or was archived — reject rather than
	// silently drop it from the order.
	if len(products) != len(orderedVariants) {
		log.Printf("One or more selected items are unavailable: requested %d variants, found %d", len(orderedVariants), len(products))
		return nil, appErr.ErrItemUnavailable
	}

	// All amounts are in kobo, the unit products.base_price is stored in.
	var subtotal, discountAmount int64
	for i := range products {
		p := &products[i]
		quantity := quantities[p.VariantPublicID]
		p.UnitPrice = unitPriceAfterDiscount(p.BasePrice, p.DiscountPercentage)
		subtotal += p.UnitPrice * quantity
		discountAmount += (p.BasePrice - p.UnitPrice) * quantity
	}

	order := CreateOrder{
		OrderPublicID:  uuid.NewString(),
		UserID:         user.ID,
		Subtotal:       subtotal,
		TotalAmount:    subtotal + deliveryFeeKobo,
		DeliveryFee:    deliveryFeeKobo,
		DeliveryStatus: DeliveryStatusStitching,
		PaymentStatus:  "pending",
		Currency:       "NGN",
		RecipientName:  payload.RecipientName,
		Phone:          payload.Phone,
		FirstAddress:   payload.FirstAddress,
		SecondAddress:  payload.SecondAddress,
		City:           payload.City,
		State:          payload.State,
		PostalCode:     payload.PostalCode,
		Country:        payload.Country,
		DiscountAmount: discountAmount,
	}

	createdOrder, err := txRepo.CreateOrder(ctx, order)
	if err != nil {
		log.Printf("Error creating order, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	// products is in variant id order, the same order the rows were locked in.
	for _, p := range products {
		quantity := quantities[p.VariantPublicID]

		ok, err := txRepo.DecrementVariantStock(ctx, p.VariantID, quantity)
		if err != nil {
			log.Printf("Error decrementing variant stock, %s\n", err)
			return nil, appErr.ErrCreatingOrder
		}
		if !ok {
			// The deferred Rollback undoes the whole order.
			return nil, appErr.ErrStockInsufficient
		}

		orderItemPublicID := uuid.NewString()
		if err := txRepo.CreateOrderItem(ctx, createdOrder.ID, p.UnitPrice, p.UnitPrice*quantity, p.VariantID, p.ProductID, quantity, orderItemPublicID, p.ProductName); err != nil {
			log.Printf("Error creating order item, %s\n", err)
			return nil, appErr.ErrCreatingOrder
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("Error committing transaction, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	return createdOrder, nil
}

func (s *Service) GetOrderByPublicID(ctx context.Context, publicID string) (*domain.Order, error) {
	order, err := s.repo.GetOrderByPublicID(ctx, publicID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, appErr.ErrOrderNotFound
		}
		log.Printf("failed to find order %s: %v", publicID, err)
		return nil, err
	}
	return order, nil
}

// ListOrdersForUser returns a page of the authenticated user's own orders.
func (s *Service) ListOrdersForUser(ctx context.Context, userPublicID string, limit, offset int) ([]domain.Order, int64, error) {
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		return nil, 0, err
	}

	return s.repo.ListOrdersByUserID(ctx, user.ID, limit, offset)
}

// GetOrderByPublicIDForUser is the HTTP-facing lookup: it additionally
// verifies the order belongs to the requesting user, returning
// ErrOrderNotFound (not a 403) on mismatch so the response doesn't confirm
// to the caller that a given order ID exists at all.
func (s *Service) GetOrderByPublicIDForUser(ctx context.Context, userPublicID, orderPublicID string) (*domain.Order, error) {
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		return nil, err
	}

	order, err := s.repo.GetOrderByPublicID(ctx, orderPublicID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, appErr.ErrOrderNotFound
		}
		return nil, err
	}

	if order.UserID != user.ID {
		return nil, appErr.ErrOrderNotFound
	}

	return order, nil
}

// ApplyPaymentResult records a verified payment result on its order. It is
// called by the payment module (via the OrderService interface it defines)
// and runs inside the payment module's transaction, so the payment row and
// the order change commit or roll back together. status is a plain string
// so the payment package doesn't need order's PaymentStatus type.
//
// Only a successful payment changes the order. A failed attempt leaves the
// order pending, so the customer can try again until it expires; the expiry
// job then releases the stock.
//
// A success that cannot be applied returns needsRefund = true and no error:
// the money has been taken, so the payment must still be recorded as
// successful, and the caller refunds it. That happens when another payment
// already paid for the order, an admin cancelled it, or it expired and its
// stock has since been sold.
func (s *Service) ApplyPaymentResult(ctx context.Context, tx *sql.Tx, orderID int64, status string) (needsRefund bool, err error) {
	switch PaymentStatus(status) {
	case PaymentStatusFailed:
		return false, nil
	case PaymentStatusSuccess:
	default:
		return false, fmt.Errorf("unknown payment status %q", status)
	}

	txRepo := s.repo.WithTX(tx)

	paid, err := txRepo.UpdatePaymentStatusByID(ctx, orderID, PaymentStatusSuccess)
	if err != nil {
		return false, err
	}
	if !paid {
		// The order was not pending: it expired before this payment arrived,
		// was cancelled, or another payment already paid for it.
		paid, err = s.reviveExpiredOrder(ctx, tx, orderID)
		if err != nil {
			return false, err
		}
	}
	if !paid {
		return true, nil
	}

	return false, txRepo.ClearCartForOrder(ctx, orderID)
}

// reviveExpiredOrder handles a payment that succeeded after its order
// expired: it takes the stock again and marks the order paid. It works
// inside a savepoint, so if the stock has been sold in the meantime its
// changes are undone while the caller's payment update still commits.
func (s *Service) reviveExpiredOrder(ctx context.Context, tx *sql.Tx, orderID int64) (bool, error) {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT revive_order"); err != nil {
		return false, err
	}

	txRepo := s.repo.WithTX(tx)

	revived, err := txRepo.ReviveExpiredOrder(ctx, orderID)
	if err != nil {
		return false, err
	}
	if !revived {
		// Not pending and not expired: another payment already paid for this
		// order (each payment is applied only once, by FinalizePayment's
		// guard), or an admin cancelled it. The caller refunds this payment.
		log.Printf("order %d is already paid or was cancelled; its new payment will be refunded", orderID)
		_, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT revive_order")
		return false, err
	}

	if err := txRepo.LockOrderVariants(ctx, orderID); err != nil {
		return false, err
	}

	ok, err := txRepo.ReserveOrderStock(ctx, orderID)
	if err != nil {
		return false, err
	}
	if !ok {
		log.Printf("order %d was paid after it expired and its stock has since been sold; the payment will be refunded", orderID)
		_, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT revive_order")
		return false, err
	}

	if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT revive_order"); err != nil {
		return false, err
	}

	log.Printf("order %d was paid after it expired; stock taken again and order marked paid", orderID)
	return true, nil
}

// PendingOrderTTL is how long an unpaid order holds its stock. It must be
// longer than payment.PendingPaymentMaxAge plus that job's interval
// (30m + 10m). Then a payment whose webhook was missed is checked with
// Paystack before its order expires.
const PendingOrderTTL = 60 * time.Minute

const (
	orderExpiryInterval  = 5 * time.Minute
	orderExpiryBatchSize = 100
)

// ExpireStaleOrders cancels orders still unpaid after PendingOrderTTL and
// puts their stock back. Each order gets its own transaction, so one bad
// order doesn't block the rest.
func (s *Service) ExpireStaleOrders(ctx context.Context) {
	ids, err := s.repo.FindExpiredPendingOrderIDs(ctx, time.Now().Add(-PendingOrderTTL), orderExpiryBatchSize)
	if err != nil {
		log.Printf("order expiry: failed to list expired orders: %v", err)
		return
	}

	for _, id := range ids {
		if err := s.expireOrder(ctx, id); err != nil {
			log.Printf("order expiry: failed to expire order %d: %v", id, err)
		}
	}
}

func (s *Service) expireOrder(ctx context.Context, orderID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	txRepo := s.repo.WithTX(tx)

	// ExpireOrder only succeeds while the order is pending and locks the
	// order row. A payment that lands at the same moment waits for this
	// transaction to finish, then finds the order expired and goes through
	// reviveExpiredOrder.
	expired, err := txRepo.ExpireOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if !expired {
		return nil
	}

	if err := txRepo.LockOrderVariants(ctx, orderID); err != nil {
		return err
	}

	if err := txRepo.ReleaseOrderStock(ctx, orderID); err != nil {
		return err
	}

	return tx.Commit()
}

// StartOrderExpiryJob runs ExpireStaleOrders on a ticker until ctx is
// cancelled. Start it with `go` when the server starts.
func StartOrderExpiryJob(ctx context.Context, s *Service) {
	ticker := time.NewTicker(orderExpiryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.ExpireStaleOrders(ctx)
		}
	}
}
