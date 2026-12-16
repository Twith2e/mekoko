package payment

import (
	"context"
	"log"
	"time"
)

// PendingPaymentMaxAge is how long a payment can sit "pending" before the
// reconciliation job re-verifies it. This is the safety net for transactions
// that never got a webhook and whose customer never completed the callback
// redirect (closed the tab, declined silently, bank transfer never finished).
const PendingPaymentMaxAge = 30 * time.Minute

// reconciliationInterval is how often the job runs, not how old a payment
// must be — those are independent knobs.
const reconciliationInterval = 10 * time.Minute

// ReconcilePendingPayments re-verifies payment attempts older than
// PendingPaymentMaxAge and finalizes any that have actually resolved on
// Paystack's side. Each one funnels through the same idempotent
// VerifyAndFinalizeTransaction the webhook and verify-endpoint use.
func (s *Service) ReconcilePendingPayments(ctx context.Context) {
	cutoff := time.Now().Add(-PendingPaymentMaxAge)

	if err := s.repo.FailStalledSetups(ctx, cutoff); err != nil {
		log.Printf("reconciliation: failed to close stalled payment setups: %v", err)
	}

	pending, err := s.repo.FindStalePendingPayments(ctx, cutoff)
	if err != nil {
		log.Printf("reconciliation: failed to list stale pending payments: %v", err)
		return
	}

	for _, p := range pending {
		if _, err := s.VerifyAndFinalizeTransaction(ctx, p.ProviderReference); err != nil {
			log.Printf("reconciliation: failed to finalize %s (order %d): %v", p.ProviderReference, p.OrderID, err)
		}
	}
}

// StartReconciliationJob runs ReconcilePendingPayments on a ticker until ctx
// is cancelled. Intended to be launched with `go` from server startup.
func StartReconciliationJob(ctx context.Context, s *Service) {
	ticker := time.NewTicker(reconciliationInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.ReconcilePendingPayments(ctx)
			s.ReconcileRefunds(ctx)
		}
	}
}
