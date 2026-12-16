package order

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	appErr "mekoko/internal/errors"
	"mekoko/internal/orderemail"
)

// deliveryTransitions lists where a paid order can move from each delivery
// status. Orders only move forward, except that "tangled" (a problem with
// the order) can be set at any point before delivery and cleared back to any
// status before delivery. "cancelled" is not reachable here: cancelling an
// order also returns stock and refunds the payment, so it has its own flow.
var deliveryTransitions = map[DeliveryStatus][]DeliveryStatus{
	DeliveryStatusStitching: {DeliveryStatusYarnReady, DeliveryStatusTangled},
	DeliveryStatusYarnReady: {DeliveryStatusInTransit, DeliveryStatusTangled},
	DeliveryStatusInTransit: {DeliveryStatusDelivered, DeliveryStatusTangled},
	DeliveryStatusTangled:   {DeliveryStatusStitching, DeliveryStatusYarnReady, DeliveryStatusInTransit, DeliveryStatusDelivered},
}

// deliveryEmails is the email the customer gets when their order reaches
// each delivery status.
var deliveryEmails = map[DeliveryStatus]string{
	DeliveryStatusInTransit: orderemail.OrderShipped,
	DeliveryStatusDelivered: orderemail.OrderDelivered,
}

func canMoveDelivery(from, to DeliveryStatus) bool {
	for _, allowed := range deliveryTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// AdminOrderDetail is an order with its items, payment attempts and refunds.
type AdminOrderDetail struct {
	AdminOrder
	Items    []AdminOrderItem
	Payments []AdminOrderPayment
	Refunds  []AdminOrderRefund
}

// CancelOrder cancels an order inside tx and puts its stock back. It is
// called by the payment module, which records the refunds in the same
// transaction and sends them once it commits. An order can be cancelled
// until it ships; an unpaid one simply stops waiting for payment.
func (s *Service) CancelOrder(ctx context.Context, tx *sql.Tx, publicID, reason string) (int64, error) {
	txRepo := s.repo.WithTX(tx)

	orderID, paymentStatus, deliveryStatus, err := txRepo.LockOrderForCancel(ctx, publicID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, appErr.ErrOrderNotFound
		}
		return 0, err
	}

	switch DeliveryStatus(deliveryStatus) {
	case DeliveryStatusUnraveled:
		return 0, appErr.ErrOrderAlreadyCancelled
	case DeliveryStatusInTransit, DeliveryStatusDelivered:
		return 0, appErr.ErrOrderAlreadyShipped
	}
	if PaymentStatus(paymentStatus) == PaymentStatusFailed {
		// Failed orders are the ones that expired unpaid, which the expiry
		// job has already cancelled.
		return 0, appErr.ErrOrderAlreadyCancelled
	}

	cancelled, err := txRepo.CancelOrder(ctx, orderID, reason)
	if err != nil {
		return 0, err
	}
	if !cancelled {
		// The row is locked, so this means the checks above and the
		// UPDATE's guard disagree about a status.
		return 0, fmt.Errorf("order %d in state %s/%s could not be cancelled", orderID, paymentStatus, deliveryStatus)
	}

	if err := txRepo.LockOrderVariants(ctx, orderID); err != nil {
		return 0, err
	}
	if err := txRepo.ReleaseOrderStock(ctx, orderID); err != nil {
		return 0, err
	}

	return orderID, nil
}

func (s *Service) ListOrdersForAdmin(ctx context.Context, filter AdminOrderFilter, limit, offset int) ([]AdminOrder, int64, error) {
	orders, count, err := s.repo.ListOrdersForAdmin(ctx, filter, limit, offset)
	if err != nil {
		log.Printf("failed to list orders for admin: %v", err)
		return nil, 0, err
	}
	return orders, count, nil
}

func (s *Service) GetOrderDetailForAdmin(ctx context.Context, publicID string) (*AdminOrderDetail, error) {
	order, err := s.repo.GetOrderForAdmin(ctx, publicID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, appErr.ErrOrderNotFound
		}
		log.Printf("failed to find order %s for admin: %v", publicID, err)
		return nil, err
	}

	items, err := s.repo.GetOrderItemsForAdmin(ctx, order.Order.ID)
	if err != nil {
		log.Printf("failed to list items of order %s: %v", publicID, err)
		return nil, err
	}

	payments, err := s.repo.GetOrderPaymentsForAdmin(ctx, order.Order.ID)
	if err != nil {
		log.Printf("failed to list payments of order %s: %v", publicID, err)
		return nil, err
	}

	refunds, err := s.repo.GetOrderRefundsForAdmin(ctx, order.Order.ID)
	if err != nil {
		log.Printf("failed to list refunds of order %s: %v", publicID, err)
		return nil, err
	}

	return &AdminOrderDetail{AdminOrder: *order, Items: items, Payments: payments, Refunds: refunds}, nil
}

// UpdateDeliveryStatus moves a paid order to its next delivery status.
func (s *Service) UpdateDeliveryStatus(ctx context.Context, publicID string, to DeliveryStatus) (*AdminOrderDetail, error) {
	order, err := s.repo.GetOrderByPublicID(ctx, publicID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, appErr.ErrOrderNotFound
		}
		log.Printf("failed to find order %s: %v", publicID, err)
		return nil, err
	}

	if PaymentStatus(order.PaymentStatus) != PaymentStatusSuccess {
		return nil, appErr.ErrOrderNotPaid
	}

	from := DeliveryStatus(order.DeliveryStatus)
	if !canMoveDelivery(from, to) {
		return nil, appErr.ErrInvalidStatusTransition
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	updated, err := s.repo.WithTX(tx).UpdateDeliveryStatus(ctx, order.ID, from, to)
	if err != nil {
		log.Printf("failed to move order %s from %s to %s: %v", publicID, from, to, err)
		return nil, err
	}
	if !updated {
		// Someone else changed the order between the read and the update.
		return nil, appErr.ErrInvalidStatusTransition
	}

	// Tell the customer when the order leaves and when it arrives. Queued in
	// the same transaction as the change; keyed by order, so an order that
	// goes in_transit -> tangled -> in_transit is only emailed once.
	if kind := deliveryEmails[to]; kind != "" {
		if err := s.mailer.Queue(ctx, tx, kind, kind+":"+order.PublicID, order.ID, orderemail.Details{}); err != nil {
			log.Printf("failed to queue %s email for order %s: %v", kind, publicID, err)
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.mailer.Wake()

	return s.GetOrderDetailForAdmin(ctx, publicID)
}
