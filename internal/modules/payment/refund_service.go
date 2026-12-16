package payment

import (
	"context"
	"errors"
	"log"
	"mekoko/internal/orderemail"
	"strings"
	"time"

	appErr "mekoko/internal/errors"
)

// Refunds are always for the whole payment. Each is recorded in the same
// transaction as the change that makes it necessary (cancelling the order,
// or a payment the order can't take), then sent to Paystack once that
// transaction has committed, so no database transaction waits on Paystack.
// A refund that was recorded but never sent, because the server stopped in
// between, is sent by the refund job.

const (
	// refundSendDelay is how long the refund job leaves a new refund for the
	// request that recorded it to send.
	refundSendDelay = 2 * time.Minute
	// refundSyncInterval is how often the refund job asks Paystack about a
	// refund whose result hasn't arrived by webhook.
	refundSyncInterval = 30 * time.Minute
)

// CancelOrder cancels an order, puts its stock back and refunds every
// successful payment on it. The order stays cancelled even if a refund
// can't be sent; the refund is then marked failed for an admin to retry.
func (s *Service) CancelOrder(ctx context.Context, orderPublicID, reason string) ([]Refund, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	orderID, err := s.orderService.CancelOrder(ctx, tx, orderPublicID, reason)
	if err != nil {
		return nil, err
	}

	txRepo := s.repo.WithTx(tx)
	payments, err := txRepo.FindUnrefundedSuccessfulPayments(ctx, orderID)
	if err != nil {
		return nil, err
	}

	refundIDs := make([]int64, 0, len(payments))
	var refundTotal int64
	for _, p := range payments {
		id, created, err := txRepo.CreateRefund(ctx, p, "Order cancelled: "+reason)
		if err != nil {
			return nil, err
		}
		if created {
			refundIDs = append(refundIDs, id)
			refundTotal += p.Amount
		}
	}

	// Queued in the same transaction, so the customer is emailed if and
	// only if the cancellation commits.
	if err := s.mailer.Queue(ctx, tx, orderemail.OrderCancelled, "order_cancelled:"+orderPublicID,
		orderID, orderemail.Details{AmountKobo: refundTotal, Reason: reason}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.mailer.Wake()

	log.Printf("order %s cancelled by admin; refunding %d payment(s)", orderPublicID, len(refundIDs))
	for _, id := range refundIDs {
		s.sendRefund(ctx, id)
	}

	return s.repo.FindRefundsForOrder(ctx, orderPublicID)
}

// RetryRefunds resends an order's failed refunds.
func (s *Service) RetryRefunds(ctx context.Context, orderPublicID string) ([]Refund, error) {
	refunds, err := s.repo.FindRefundsForOrder(ctx, orderPublicID)
	if err != nil {
		return nil, err
	}
	if len(refunds) == 0 {
		return nil, appErr.ErrRefundNotFound
	}

	retried := 0
	for _, f := range refunds {
		if f.Status != RefundFailed {
			continue
		}
		reset, err := s.repo.ResetFailedRefund(ctx, f.ID)
		if err != nil {
			return nil, err
		}
		if reset {
			retried++
			s.sendRefund(ctx, f.ID)
		}
	}
	if retried == 0 {
		return nil, appErr.ErrRefundNotRetryable
	}

	return s.repo.FindRefundsForOrder(ctx, orderPublicID)
}

// sendRefund sends a recorded refund to Paystack and records the outcome.
// It never returns an error: the outcome is stored on the refund, where the
// admin order page and the refund job see it.
func (s *Service) sendRefund(ctx context.Context, refundID int64) {
	// Finish even if the request that triggered this is cancelled (the
	// admin closed the page): stopping halfway would leave a refund Paystack
	// may have accepted marked as failed. The Paystack client's own timeout
	// still bounds it.
	ctx = context.WithoutCancel(ctx)

	refund, claimed, err := s.repo.ClaimRefundForSend(ctx, refundID)
	if err != nil {
		log.Printf("refund %d: failed to claim for sending: %v", refundID, err)
		return
	}
	if !claimed {
		return
	}

	result, err := s.paystack.CreateRefund(ctx, refund.PaymentReference, refund.Amount, refund.Currency, refund.Reason)
	if err != nil {
		// Paystack refusing is definite. Anything else (a timeout, a lost
		// connection, an unreadable reply) may still have reached Paystack,
		// so the admin is told to check before retrying; a duplicate refund
		// would be refused by Paystack anyway, as it exceeds the amount left.
		reason := "No clear answer from Paystack; check this transaction in the Paystack dashboard before retrying"
		var paystackErr *appErr.PaystackError
		if errors.As(err, &paystackErr) {
			reason = "Paystack refused the refund: " + paystackErr.Message
		}
		// Grep for "REFUND FAILED" to alert on refunds that need an admin.
		log.Printf("REFUND FAILED: refund %s for payment %s (order %d): %v",
			refund.PublicID, refund.PaymentReference, refund.OrderID, err)
		if markErr := s.repo.MarkRefundSendFailed(ctx, refund.ID, reason); markErr != nil {
			log.Printf("refund %s: failed to record send failure: %v", refund.PublicID, markErr)
		}
		return
	}

	status := refundStatusFromPaystack(result.Data.Status)
	if err := s.repo.MarkRefundSent(ctx, refund.ID, result.Data.ID, status); err != nil {
		// Paystack has the refund but we couldn't record its id. Log both
		// ids so it can be matched up by hand.
		log.Printf("REFUND FAILED: refund %s was accepted by Paystack as %d but could not be recorded: %v",
			refund.PublicID, result.Data.ID, err)
		return
	}
	log.Printf("refund %s for payment %s sent to Paystack (id %d, %s)", refund.PublicID, refund.PaymentReference, result.Data.ID, status)

	if status == RefundProcessed {
		// Rare: Paystack usually processes refunds later.
		if err := s.queueRefundProcessedEmail(ctx, s.db, *refund); err != nil {
			log.Printf("refund %s: failed to queue processed email: %v", refund.PublicID, err)
		}
		s.mailer.Wake()
	}
}

func (s *Service) queueRefundProcessedEmail(ctx context.Context, db orderemail.DB, refund Refund) error {
	return s.mailer.Queue(ctx, db, orderemail.RefundProcessed, "refund_processed:"+refund.PublicID,
		refund.OrderID, orderemail.Details{AmountKobo: refund.Amount})
}

// syncRefund asks Paystack for the current state of a refund it accepted.
func (s *Service) syncRefund(ctx context.Context, refund Refund) {
	if !refund.ProviderRefundID.Valid {
		return
	}

	result, err := s.paystack.FetchRefund(ctx, refund.ProviderRefundID.Int64)
	if err != nil {
		log.Printf("refund %s: failed to fetch from Paystack: %v", refund.PublicID, err)
		return
	}

	status := refundStatusFromPaystack(result.Data.Status)
	changed := status != refund.Status
	lastError := ""
	switch status {
	case RefundFailed:
		lastError = "Paystack could not complete the refund; handle it in the Paystack dashboard"
		if changed {
			log.Printf("REFUND FAILED: Paystack failed refund %s (Paystack id %d)", refund.PublicID, refund.ProviderRefundID.Int64)
		}
	case RefundNeedsAttention:
		lastError = "Paystack needs the customer's bank details; finish it in the Paystack dashboard"
		if changed {
			log.Printf("REFUND FAILED: refund %s needs attention in the Paystack dashboard", refund.PublicID)
		}
	}

	if err := s.recordRefundStatus(ctx, refund, status, lastError, changed); err != nil {
		log.Printf("refund %s: failed to record status %s: %v", refund.PublicID, status, err)
	}
}

// recordRefundStatus stores a refund's new status. When the refund has just
// been processed, it queues the customer's email in the same transaction, so
// the email can't be lost between the two.
func (s *Service) recordRefundStatus(ctx context.Context, refund Refund, status, lastError string, changed bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	txRepo := s.repo.WithTx(tx)
	if err := txRepo.UpdateRefundStatus(ctx, refund.ID, status, lastError); err != nil {
		return err
	}

	emailQueued := false
	if changed && status == RefundProcessed {
		if err := s.queueRefundProcessedEmail(ctx, tx, refund); err != nil {
			return err
		}
		emailQueued = true
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	if emailQueued {
		s.mailer.Wake()
	}
	return nil
}

// HandleRefundEvent re-checks the refunds of a transaction when Paystack
// sends a refund webhook. As with charges, the webhook only prompts a check;
// the status comes from Paystack's API.
func (s *Service) HandleRefundEvent(ctx context.Context, transactionReference string) {
	refunds, err := s.repo.FindRefundsByPaymentReference(ctx, transactionReference)
	if err != nil {
		log.Printf("refund webhook: failed to find refunds for %s: %v", transactionReference, err)
		return
	}
	for _, f := range refunds {
		s.syncRefund(ctx, f)
	}
}

// ReconcileRefunds sends refunds that were recorded but never sent, and
// checks on accepted refunds whose result hasn't arrived by webhook.
func (s *Service) ReconcileRefunds(ctx context.Context) {
	now := time.Now()
	refunds, err := s.repo.FindRefundsToReconcile(ctx, now.Add(-refundSendDelay), now.Add(-refundSyncInterval))
	if err != nil {
		log.Printf("refund job: failed to list refunds: %v", err)
		return
	}

	for _, f := range refunds {
		if f.Status == RefundRequested {
			s.sendRefund(ctx, f.ID)
		} else {
			s.syncRefund(ctx, f)
		}
	}
}

// refundStatusFromPaystack maps Paystack's refund status (pending,
// processing, processed, failed, needs-attention) onto ours.
func refundStatusFromPaystack(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "processed":
		return RefundProcessed
	case "failed":
		return RefundFailed
	case "needs-attention":
		return RefundNeedsAttention
	default:
		return RefundPending
	}
}
