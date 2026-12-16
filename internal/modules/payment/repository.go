package payment

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"github.com/lib/pq"
)

type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type Repository struct {
	db DBTX
}

func NewRepository(db DBTX) *Repository {
	return &Repository{db: db}
}

func (r *Repository) WithTx(db *sql.Tx) *Repository {
	return &Repository{db: db}
}

// Payment mirrors a row in the payments table.
type Payment struct {
	ID                int64
	PublicID          string
	OrderID           int64
	Provider          string
	ProviderReference string
	AuthorizationURL  string
	IdempotencyKey    string
	Amount            int64
	Currency          string
	Status            string
}

// PendingPayment is the narrow projection FindStalePendingPayments needs —
// just enough to re-verify and finalize each one.
type PendingPayment struct {
	ProviderReference string
	OrderID           int64
}

type CreatePaymentParams struct {
	PublicID          string
	OrderID           int64
	Provider          string
	ProviderReference string
	AuthorizationURL  string
	IdempotencyKey    string
	Amount            int64
	Currency          string
}

func (r *Repository) CreatePayment(ctx context.Context, p CreatePaymentParams) error {
	query := `
		INSERT INTO payments (public_id, order_id, provider, provider_reference, authorization_url, idempotency_key, amount, currency, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'pending')
	`

	authURL := sql.NullString{String: p.AuthorizationURL, Valid: p.AuthorizationURL != ""}
	_, err := r.db.ExecContext(ctx, query, p.PublicID, p.OrderID, p.Provider, p.ProviderReference, authURL, p.IdempotencyKey, p.Amount, p.Currency)
	if err != nil && !isUniqueViolation(err) {
		log.Printf("CreatePayment: failed to insert payment for order %d (reference %s): %v", p.OrderID, p.ProviderReference, err)
	}
	return err
}

// isUniqueViolation reports whether err is Postgres refusing a duplicate
// (SQLSTATE 23505). For payments that means a concurrent request already
// created the attempt.
func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

// FindPendingPaymentForOrder returns the order's open attempt, if any. The
// payments_one_pending_per_order index allows at most one.
func (r *Repository) FindPendingPaymentForOrder(ctx context.Context, orderID int64) (*Payment, error) {
	query := `
		SELECT id, public_id, order_id, provider, provider_reference, authorization_url, idempotency_key, amount, currency, status
		FROM payments
		WHERE order_id = $1 AND status = 'pending'
	`

	payment, err := r.scanPayment(r.db.QueryRowContext(ctx, query, orderID))
	if err != nil && err != sql.ErrNoRows {
		log.Printf("FindPendingPaymentForOrder: query failed for order %d: %v", orderID, err)
	}
	return payment, err
}

// SetAuthorizationURL stores the checkout URL Paystack returned for an
// attempt, once initialization succeeds.
func (r *Repository) SetAuthorizationURL(ctx context.Context, reference, authorizationURL string) error {
	query := `
		UPDATE payments
		SET authorization_url = $1, updated_at = NOW()
		WHERE provider_reference = $2
	`

	_, err := r.db.ExecContext(ctx, query, authorizationURL, reference)
	return err
}

// MarkSetupFailed closes an attempt whose Paystack initialization failed, so
// the order can start a new one.
func (r *Repository) MarkSetupFailed(ctx context.Context, reference string) error {
	query := `
		UPDATE payments
		SET status = 'failed', updated_at = NOW()
		WHERE provider_reference = $1 AND status = 'pending' AND authorization_url IS NULL
	`

	_, err := r.db.ExecContext(ctx, query, reference)
	return err
}

// FailStalledSetups closes attempts that never got a checkout URL: Paystack
// initialization failed and MarkSetupFailed did not run (crash, DB error).
// Paystack has no usable transaction for them, so there is nothing to verify.
func (r *Repository) FailStalledSetups(ctx context.Context, cutoff time.Time) error {
	query := `
		UPDATE payments
		SET status = 'failed', updated_at = NOW()
		WHERE status = 'pending' AND authorization_url IS NULL AND created_at < $1
	`

	_, err := r.db.ExecContext(ctx, query, cutoff)
	return err
}

// PaymentBelongsToUser reports whether the payment with this reference is
// for an order owned by the user.
func (r *Repository) PaymentBelongsToUser(ctx context.Context, reference, userPublicID string) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM payments p
			JOIN orders o ON o.id = p.order_id
			JOIN users u ON u.id = o.user_id
			WHERE p.provider_reference = $1 AND u.public_id = $2
		)
	`

	var owned bool
	err := r.db.QueryRowContext(ctx, query, reference, userPublicID).Scan(&owned)
	return owned, err
}

// FindPaymentByIdempotencyKey: sql.ErrNoRows is the expected, common case
// (no prior attempt with this key) and is deliberately not logged — only
// unexpected DB failures are.
func (r *Repository) FindPaymentByIdempotencyKey(ctx context.Context, orderID int64, idempotencyKey string) (*Payment, error) {
	query := `
		SELECT id, public_id, order_id, provider, provider_reference, authorization_url, idempotency_key, amount, currency, status
		FROM payments
		WHERE order_id = $1 AND idempotency_key = $2
	`

	payment, err := r.scanPayment(r.db.QueryRowContext(ctx, query, orderID, idempotencyKey))
	if err != nil && err != sql.ErrNoRows {
		log.Printf("FindPaymentByIdempotencyKey: query failed for order %d: %v", orderID, err)
	}
	return payment, err
}

// FindPaymentByReference: unlike the idempotency-key lookup, sql.ErrNoRows
// here IS unexpected — this is called with a reference Paystack just
// confirmed, so a missing row means our own data is inconsistent, not that
// nothing was found yet. Always logged.
func (r *Repository) FindPaymentByReference(ctx context.Context, reference string) (*Payment, error) {
	query := `
		SELECT id, public_id, order_id, provider, provider_reference, authorization_url, idempotency_key, amount, currency, status
		FROM payments
		WHERE provider_reference = $1
	`

	payment, err := r.scanPayment(r.db.QueryRowContext(ctx, query, reference))
	if err != nil {
		log.Printf("FindPaymentByReference: lookup failed for reference %s: %v", reference, err)
	}
	return payment, err
}

func (r *Repository) scanPayment(row *sql.Row) (*Payment, error) {
	var p Payment
	var authURL sql.NullString

	if err := row.Scan(&p.ID, &p.PublicID, &p.OrderID, &p.Provider, &p.ProviderReference, &authURL, &p.IdempotencyKey, &p.Amount, &p.Currency, &p.Status); err != nil {
		return nil, err
	}

	p.AuthorizationURL = authURL.String
	return &p, nil
}

// FinalizePayment atomically records a payment's final status. The guard
// allows pending → success/failed, and failed → success: reconciliation
// marks abandoned checkouts failed, but the customer can still complete that
// checkout later, and Paystack's "success" is final. RowsAffected==0 means
// another trigger (webhook, verify endpoint, reconciliation job) already
// recorded it; callers should treat that as a no-op, not an error.
func (r *Repository) FinalizePayment(ctx context.Context, reference, status string, paidAt *time.Time) (bool, error) {
	query := `
		UPDATE payments
		SET status = $1, paid_at = $2, updated_at = NOW()
		WHERE provider_reference = $3
		  AND (status = 'pending' OR (status = 'failed' AND $1 = 'success'))
	`

	res, err := r.db.ExecContext(ctx, query, status, paidAt, reference)
	if err != nil {
		log.Printf("FinalizePayment: update failed for reference %s: %v", reference, err)
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		log.Printf("FinalizePayment: RowsAffected failed for reference %s: %v", reference, err)
		return false, err
	}

	return affected == 1, nil
}

// FindStalePendingPayments returns payment attempts still "pending" after
// cutoff — the reconciliation job's input: transactions that never got a
// webhook and whose customer never hit the callback redirect either.
func (r *Repository) FindStalePendingPayments(ctx context.Context, cutoff time.Time) ([]PendingPayment, error) {
	query := `
		SELECT provider_reference, order_id
		FROM payments
		WHERE status = 'pending' AND authorization_url IS NOT NULL AND created_at < $1
	`

	rows, err := r.db.QueryContext(ctx, query, cutoff)
	if err != nil {
		log.Printf("FindStalePendingPayments: query failed: %v", err)
		return nil, err
	}
	defer rows.Close()

	pending := make([]PendingPayment, 0)
	for rows.Next() {
		var p PendingPayment
		if err := rows.Scan(&p.ProviderReference, &p.OrderID); err != nil {
			log.Printf("FindStalePendingPayments: scan failed: %v", err)
			return nil, err
		}
		pending = append(pending, p)
	}

	if err := rows.Err(); err != nil {
		log.Printf("FindStalePendingPayments: rows iteration failed: %v", err)
		return nil, err
	}

	return pending, nil
}
