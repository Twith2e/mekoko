package order

import (
	"context"
	"database/sql"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"

	"github.com/google/uuid"
)

type Service struct {
	repo *Repository
	db   *sql.DB
}

func NewService(repo *Repository, db *sql.DB) *Service {
	return &Service{
		repo: repo,
		db:   db,
	}
}

func (s *Service) CreateOrder(ctx context.Context, userPublicID string, payload CreateOrderRequest) (*domain.Order, error) {
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		log.Printf("Error finding user: %s\n", err)
		return nil, err
	}

	orderedItemsMap := make(map[string]*Order)
	orderedVariants := make([]string, 0, len(payload.Order))
	subtotal := int64(0)
	deliveryFee := int64(5000) // Assuming a fixed delivery fee for simplicity

	for _, p := range payload.Order {
		if orderedItemsMap[p.VariantID] == nil {
			orderedItemsMap[p.VariantID] = &Order{
				VariantID: p.VariantID,
				Quantity:  p.Quantity,
			}
			orderedVariants = append(orderedVariants, p.VariantID)

		} else {
			orderedItemsMap[p.VariantID].Quantity += p.Quantity
		}
	}

	products, err := s.repo.FetchProducts(ctx, orderedVariants)
	if err != nil {
		log.Printf("Error fetching products with variant id array, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	// Every requested variant must resolve to a real product row. orderedVariants
	// is already de-duplicated, so a count mismatch means at least one variant
	// was not found — reject rather than silently drop it from the order.
	if len(products) != len(orderedVariants) {
		log.Printf("One or more selected items are unavailable, expected %v but got %v\n", (orderedVariants), (products))
		return nil, appErr.ErrCreatingOrder
	}

	// Authoritative stock enforcement happens atomically inside the transaction
	// (see DecrementVariantStock); here we only total the order.
	for _, p := range products {
		subtotal += p.BasePrice * orderedItemsMap[p.VariantPublicID].Quantity
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("Error starting transaction, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	defer tx.Rollback()

	txRepo := s.repo.WithTX(tx)

	order := CreateOrder{
		OrderPublicID:  uuid.NewString(),
		UserID:         user.ID,
		Subtotal:       subtotal * 100,
		TotalAmount:    (subtotal + deliveryFee) * 100,
		DeliveryFee:    deliveryFee * 100,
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
		DiscountAmount: 0,
	}

	createdOrder, err := txRepo.CreateOrder(ctx, order)
	if err != nil {
		log.Printf("Error creating order, %s\n", err)
		return nil, appErr.ErrCreatingOrder
	}

	for _, p := range products {
		quantity := orderedItemsMap[p.VariantPublicID].Quantity

		ok, err := txRepo.DecrementVariantStock(ctx, p.VariantPublicID, quantity)
		if err != nil {
			log.Printf("Error decrementing variant stock, %s\n", err)
			return nil, appErr.ErrStockInsufficient
		}
		if !ok {
			// Another order took the stock between fetch and commit; the
			// deferred Rollback unwinds this whole order.
			log.Printf("One or more selected items are unavailable, expected %v but got %v\n", (orderedVariants), (products))
			return nil, appErr.ErrStockInsufficient
		}

		orderItemPublicID := uuid.NewString()
		if err := txRepo.CreateOrderItem(ctx, createdOrder.ID, p.BasePrice, p.BasePrice*quantity, p.VariantID, p.ProductID, quantity, orderItemPublicID, p.ProductName); err != nil {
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

// UpdatePaymentStatus is called by the payment module (via the OrderService
// interface it defines) once a Paystack transaction has been verified. status
// is a plain string, not the order package's PaymentStatus type, so the
// payment package doesn't need to import order's internal status enum.
func (s *Service) UpdatePaymentStatus(ctx context.Context, orderID int64, status string) (bool, error) {
	return s.repo.UpdatePaymentStatusByID(ctx, orderID, PaymentStatus(status))
}
