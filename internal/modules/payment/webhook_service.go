package payment

import (
	"context"
	"database/sql"
	"log"
	"mekoko/internal/orderemail"
	"strings"
	"time"
)

// VerifyAndFinalizeTransaction is the single source of truth for payment
// confirmation. It's invoked from three independent triggers — the webhook,
// the frontend's post-redirect verify call, and the reconciliation job — and
// is idempotent: whichever trigger gets there first wins, the rest are
// no-ops. The webhook payload itself is never trusted directly; Verify is
// always what actually decides the outcome.
// The returned string is the resolved payment status ("success", "failed",
// or "pending" if Paystack hasn't settled it yet) — callers that only care
// about finalization side effects (webhook, reconciliation) can discard it.
func (s *Service) VerifyAndFinalizeTransaction(ctx context.Context, reference string) (string, error) {
	result, err := s.paystack.VerifyTransaction(ctx, reference)
	if err != nil {
		log.Printf("VerifyAndFinalizeTransaction: paystack verify failed for reference %s: %v", reference, err)
		return "", err
	}

	payment, err := s.repo.FindPaymentByReference(ctx, reference)
	if err != nil {
		// Already logged inside FindPaymentByReference with query context.
		return "", err
	}

	var status string
	switch result.Data.Status {
	case "success":
		status = "success"
	case "failed", "abandoned", "reversed":
		status = "failed"
	default:
		// Still pending/ongoing/processing/queued on Paystack's side —
		// nothing to finalize yet.
		return "pending", nil
	}

	// Never trust a "success" whose amount or currency doesn't match what we
	// expected — this should never legitimately happen, so it's worth a loud,
	// distinct log line rather than silently recording the order as paid.
	if status == "success" && (result.Data.Amount != payment.Amount || !strings.EqualFold(result.Data.Currency, payment.Currency)) {
		log.Printf("SECURITY: amount/currency mismatch for reference %s: expected %d %s, got %d %s — marking failed",
			reference, payment.Amount, payment.Currency, result.Data.Amount, result.Data.Currency)
		status = "failed"
	}

	// The payment row and the order change commit together. If the order
	// update fails, the payment stays pending and reconciliation retries it.
	// Before this, a failure here left the payment finalized and the order
	// stuck unpaid with nothing to retry it.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	finalized, err := s.repo.WithTx(tx).FinalizePayment(ctx, reference, status, parsePaidAt(result.Data.PaidAt))
	if err != nil {
		// Already logged inside FinalizePayment with query context.
		return "", err
	}
	if !finalized {
		// Another trigger already finalized this payment — the resolved
		// status is still accurate to report even though we didn't apply it.
		return status, nil
	}

	needsRefund, err := s.orderService.ApplyPaymentResult(ctx, tx, payment.OrderID, status)
	if err != nil {
		log.Printf("failed to apply payment %s to order %d: %v", reference, payment.OrderID, err)
		return "", err
	}

	// The order couldn't take this payment (already paid, cancelled, or
	// sold out after expiring). The money has been taken, so give it back.
	var refundID int64
	if needsRefund {
		id, created, err := s.repo.WithTx(tx).CreateRefund(ctx, *payment,
			"Payment could not be applied: the order was already paid, cancelled or sold out")
		if err != nil {
			log.Printf("failed to record refund for payment %s: %v", reference, err)
			return "", err
		}
		if created {
			refundID = id
			if err := s.mailer.Queue(ctx, tx, orderemail.PaymentRefunded, "payment_refunded:"+reference,
				payment.OrderID, orderemail.Details{AmountKobo: payment.Amount}); err != nil {
				log.Printf("failed to queue refund email for payment %s: %v", reference, err)
				return "", err
			}
		}
	}

	// This payment paid for its order: confirm it to the customer. Keyed by
	// order, so an order is confirmed once however it came to be paid.
	confirmed := false
	if status == "success" && !needsRefund {
		orderPublicID, err := s.orderPublicID(ctx, tx, payment.OrderID)
		if err != nil {
			return "", err
		}
		if err := s.mailer.Queue(ctx, tx, orderemail.OrderConfirmed, "order_confirmed:"+orderPublicID,
			payment.OrderID, orderemail.Details{}); err != nil {
			log.Printf("failed to queue confirmation email for order %d: %v", payment.OrderID, err)
			return "", err
		}
		confirmed = true
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	if refundID != 0 || confirmed {
		s.mailer.Wake()
	}

	if refundID != 0 {
		log.Printf("payment %s could not be applied to order %d; refunding it", reference, payment.OrderID)
		s.sendRefund(ctx, refundID)
	}

	return status, nil
}

// ValidateWebhookSignature keeps the Paystack client encapsulated in the
// service layer so handlers never hold their own reference to it.
func (s *Service) ValidateWebhookSignature(signature string, body []byte) bool {
	return s.paystack.ValidateSignature(context.Background(), signature, body)
}

// parsePaidAt tolerates the empty string Paystack sends for transactions
// that never completed.
func parsePaidAt(raw string) *time.Time {
	if raw == "" {
		return nil
	}

	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		log.Printf("failed to parse paid_at %q: %v", raw, err)
		return nil
	}

	return &t
}

func (s *Service) orderPublicID(ctx context.Context, tx *sql.Tx, orderID int64) (string, error) {
	var publicID string
	err := tx.QueryRowContext(ctx, `SELECT public_id FROM orders WHERE id = $1`, orderID).Scan(&publicID)
	return publicID, err
}
