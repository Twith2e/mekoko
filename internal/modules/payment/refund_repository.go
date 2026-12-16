package payment

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

// Refund statuses, as stored. Paystack's own statuses are mapped onto these
// by refundStatusFromPaystack.
const (
	RefundRequested      = "requested"
	RefundPending        = "pending"
	RefundProcessed      = "processed"
	RefundFailed         = "failed"
	RefundNeedsAttention = "needs_attention"
)

// Refund is a refund row with the reference of the payment it refunds.
type Refund struct {
	ID               int64
	PublicID         string
	OrderID          int64
	Amount           int64
	Currency         string
	Status           string
	Reason           string
	LastError        string
	PaymentReference string
	ProviderRefundID sql.NullInt64
}

const refundColumns = `
	r.id, r.public_id, r.order_id, r.amount, r.currency, r.status, r.reason,
	COALESCE(r.last_error, ''), p.provider_reference, r.provider_refund_id
`

func scanRefunds(rows *sql.Rows) ([]Refund, error) {
	defer rows.Close()

	refunds := make([]Refund, 0)
	for rows.Next() {
		var f Refund
		if err := rows.Scan(&f.ID, &f.PublicID, &f.OrderID, &f.Amount, &f.Currency, &f.Status, &f.Reason,
			&f.LastError, &f.PaymentReference, &f.ProviderRefundID); err != nil {
			return nil, err
		}
		refunds = append(refunds, f)
	}
	return refunds, rows.Err()
}

func (r *Repository) queryRefunds(ctx context.Context, query string, args ...any) ([]Refund, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanRefunds(rows)
}

// FindUnrefundedSuccessfulPayments returns the order's successful payments
// that have no refund yet.
func (r *Repository) FindUnrefundedSuccessfulPayments(ctx context.Context, orderID int64) ([]Payment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.public_id, p.order_id, p.provider, p.provider_reference, COALESCE(p.authorization_url, ''),
		       p.idempotency_key, p.amount, p.currency, p.status
		FROM payments p
		WHERE p.order_id = $1 AND p.status = 'success'
		  AND NOT EXISTS (SELECT 1 FROM refunds r WHERE r.payment_id = p.id)
		ORDER BY p.id
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	payments := make([]Payment, 0)
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.PublicID, &p.OrderID, &p.Provider, &p.ProviderReference, &p.AuthorizationURL,
			&p.IdempotencyKey, &p.Amount, &p.Currency, &p.Status); err != nil {
			return nil, err
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}

// CreateRefund records a full refund of a payment, to be sent to Paystack
// after the transaction commits. A payment has at most one refund, so it
// returns created = false if one already exists.
func (r *Repository) CreateRefund(ctx context.Context, p Payment, reason string) (id int64, created bool, err error) {
	err = r.db.QueryRowContext(ctx, `
		INSERT INTO refunds (public_id, order_id, payment_id, amount, currency, reason)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (payment_id) DO NOTHING
		RETURNING id
	`, uuid.NewString(), p.OrderID, p.ID, p.Amount, p.Currency, reason).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return id, err == nil, err
}

// ClaimRefundForSend marks a requested refund as being sent and returns it.
// It returns false if the refund isn't waiting to be sent, or another
// sender claimed it in the last five minutes; so a refund is never sent by
// two senders at once, and a sender that died is taken over after five
// minutes.
func (r *Repository) ClaimRefundForSend(ctx context.Context, refundID int64) (*Refund, bool, error) {
	refunds, err := r.queryRefunds(ctx, `
		WITH claimed AS (
			UPDATE refunds
			SET attempted_at = NOW(), updated_at = NOW()
			WHERE id = $1 AND status = 'requested'
			  AND (attempted_at IS NULL OR attempted_at < NOW() - INTERVAL '5 minutes')
			RETURNING *
		)
		SELECT `+refundColumns+`
		FROM claimed r
		JOIN payments p ON p.id = r.payment_id
	`, refundID)
	if err != nil || len(refunds) == 0 {
		return nil, false, err
	}
	return &refunds[0], true, nil
}

// MarkRefundSent records that Paystack accepted the refund.
func (r *Repository) MarkRefundSent(ctx context.Context, refundID, providerRefundID int64, status string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE refunds
		SET provider_refund_id = $2,
		    status = $3,
		    last_error = NULL,
		    processed_at = CASE WHEN $3::text = 'processed' THEN NOW() ELSE NULL END,
		    updated_at = NOW()
		WHERE id = $1 AND status = 'requested'
	`, refundID, providerRefundID, status)
	return err
}

// MarkRefundSendFailed records that sending the refund to Paystack failed,
// and why. An admin can retry it.
func (r *Repository) MarkRefundSendFailed(ctx context.Context, refundID int64, reason string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE refunds
		SET status = 'failed', last_error = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'requested'
	`, refundID, reason)
	return err
}

// UpdateRefundStatus records the status Paystack reports for a refund it
// has accepted. A processed refund is final and is never changed. It bumps
// updated_at even when the status is unchanged, which spaces out the refund
// job's checks.
func (r *Repository) UpdateRefundStatus(ctx context.Context, refundID int64, status, lastError string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE refunds
		SET status = $2,
		    last_error = NULLIF($3, ''),
		    processed_at = CASE WHEN $2::text = 'processed' THEN NOW() ELSE processed_at END,
		    updated_at = NOW()
		WHERE id = $1 AND provider_refund_id IS NOT NULL
		  AND status IN ('pending', 'needs_attention', 'failed')
	`, refundID, status, lastError)
	return err
}

// ResetFailedRefund puts a failed refund back in the queue to be sent.
// Only refunds Paystack never accepted (no refund id) can be resent; one it
// accepted and then failed must be handled in the Paystack dashboard.
func (r *Repository) ResetFailedRefund(ctx context.Context, refundID int64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE refunds
		SET status = 'requested', attempted_at = NULL, updated_at = NOW()
		WHERE id = $1 AND status = 'failed' AND provider_refund_id IS NULL
	`, refundID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected == 1, err
}

func (r *Repository) FindRefundsForOrder(ctx context.Context, orderPublicID string) ([]Refund, error) {
	return r.queryRefunds(ctx, `
		SELECT `+refundColumns+`
		FROM refunds r
		JOIN payments p ON p.id = r.payment_id
		JOIN orders o ON o.id = r.order_id
		WHERE o.public_id = $1
		ORDER BY r.id
	`, orderPublicID)
}

func (r *Repository) FindRefundsByPaymentReference(ctx context.Context, reference string) ([]Refund, error) {
	return r.queryRefunds(ctx, `
		SELECT `+refundColumns+`
		FROM refunds r
		JOIN payments p ON p.id = r.payment_id
		WHERE p.provider_reference = $1
	`, reference)
}

// FindRefundsToReconcile returns refunds the refund job should act on:
// requested ones nobody has sent (the server stopped between recording and
// sending), and accepted ones whose result hasn't arrived by webhook.
func (r *Repository) FindRefundsToReconcile(ctx context.Context, sendCutoff, syncCutoff time.Time) ([]Refund, error) {
	return r.queryRefunds(ctx, `
		SELECT `+refundColumns+`
		FROM refunds r
		JOIN payments p ON p.id = r.payment_id
		WHERE (r.status = 'requested' AND r.created_at < $1
		       AND (r.attempted_at IS NULL OR r.attempted_at < NOW() - INTERVAL '5 minutes'))
		   OR (r.status IN ('pending', 'needs_attention') AND r.provider_refund_id IS NOT NULL
		       AND r.updated_at < $2)
		ORDER BY r.id
		LIMIT 100
	`, sendCutoff, syncCutoff)
}
