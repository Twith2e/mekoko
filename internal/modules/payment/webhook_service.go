package payment

import (
	"context"
	"log"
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

	// Never trust a "success" whose amount doesn't match what we expected —
	// this should never legitimately happen, so it's worth a loud, distinct
	// log line rather than silently recording the order as paid.
	if status == "success" && result.Data.Amount != payment.Amount {
		log.Printf("SECURITY: amount mismatch for reference %s: expected %d, got %d — marking failed", reference, payment.Amount, result.Data.Amount)
		status = "failed"
	}

	finalized, err := s.repo.FinalizePayment(ctx, reference, status, parsePaidAt(result.Data.PaidAt))
	if err != nil {
		// Already logged inside FinalizePayment with query context.
		return "", err
	}
	if !finalized {
		// Another trigger already finalized this payment — the resolved
		// status is still accurate to report even though we didn't apply it.
		return status, nil
	}

	if _, err := s.orderService.UpdatePaymentStatus(ctx, payment.OrderID, status); err != nil {
		log.Printf("payment %s finalized but failed to update order %d payment status: %v", reference, payment.OrderID, err)
		return "", err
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
