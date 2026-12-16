package order

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// adminOrderColumns is the column list the admin order reads select, in the
// order scanAdminOrder expects.
const adminOrderColumns = `
	o.id, o.public_id, o.user_id, o.subtotal, o.total_amount, o.delivery_fee,
	o.delivery_status, o.payment_status, o.currency, o.recipient_name, o.phone,
	o.address_line1, COALESCE(o.address_line2, ''), o.city, o.state, o.postal_code, o.country,
	COALESCE(o.discount_amount, 0), o.ordered_at, o.delivered_at,
	o.cancelled_at, COALESCE(o.cancel_reason, ''),
	u.email, TRIM(u.first_name || ' ' || u.last_name),
	(SELECT COALESCE(SUM(oi.quantity), 0) FROM order_items oi WHERE oi.order_id = o.id)
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAdminOrder(row rowScanner) (AdminOrder, error) {
	var a AdminOrder
	o := &a.Order
	err := row.Scan(
		&o.ID, &o.PublicID, &o.UserID, &o.Subtotal, &o.TotalAmount, &o.DeliveryFee,
		&o.DeliveryStatus, &o.PaymentStatus, &o.Currency, &o.RecipientName, &o.Phone,
		&o.FirstAddress, &o.SecondAddress, &o.City, &o.State, &o.PostalCode, &o.Country,
		&o.DiscountAmount, &o.OrderedAt, &o.DeliveredAt,
		&a.CancelledAt, &a.CancelReason,
		&a.CustomerEmail, &a.CustomerName, &a.ItemCount,
	)
	return a, err
}

// escapeLike escapes the characters ILIKE treats as wildcards.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListOrdersForAdmin returns a page of all orders, newest first, with the
// total count of orders matching the filter.
func (r *Repository) ListOrdersForAdmin(ctx context.Context, filter AdminOrderFilter, limit, offset int) ([]AdminOrder, int64, error) {
	conditions := []string{"TRUE"}
	args := []any{}
	param := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.PaymentStatus != "" {
		conditions = append(conditions, "o.payment_status = "+param(filter.PaymentStatus))
	}
	if filter.DeliveryStatus != "" {
		conditions = append(conditions, "o.delivery_status = "+param(filter.DeliveryStatus))
	}
	if filter.From != nil {
		conditions = append(conditions, "o.ordered_at >= "+param(*filter.From))
	}
	if filter.To != nil {
		conditions = append(conditions, "o.ordered_at < "+param(*filter.To))
	}
	if filter.Search != "" {
		exact := param(filter.Search)
		like := param("%" + escapeLike(filter.Search) + "%")
		conditions = append(conditions, fmt.Sprintf(
			"(o.public_id = %s OR u.email ILIKE %s OR o.recipient_name ILIKE %s OR o.phone ILIKE %s)",
			exact, like, like, like))
	}

	where := strings.Join(conditions, " AND ")
	filterArgs := append([]any{}, args...)

	query := fmt.Sprintf(`
		SELECT %s
		FROM orders o
		JOIN users u ON u.id = o.user_id
		WHERE %s
		ORDER BY o.ordered_at DESC, o.id DESC
		LIMIT %s OFFSET %s
	`, adminOrderColumns, where, param(limit), param(offset))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	orders := make([]AdminOrder, 0)
	for rows.Next() {
		order, err := scanAdminOrder(rows)
		if err != nil {
			return nil, 0, err
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var count int64
	countQuery := "SELECT COUNT(*) FROM orders o JOIN users u ON u.id = o.user_id WHERE " + where
	if err := r.db.QueryRowContext(ctx, countQuery, filterArgs...).Scan(&count); err != nil {
		return nil, 0, err
	}

	return orders, count, nil
}

// GetOrderForAdmin returns sql.ErrNoRows if there is no such order.
func (r *Repository) GetOrderForAdmin(ctx context.Context, publicID string) (*AdminOrder, error) {
	query := `
		SELECT ` + adminOrderColumns + `
		FROM orders o
		JOIN users u ON u.id = o.user_id
		WHERE o.public_id = $1
	`

	order, err := scanAdminOrder(r.db.QueryRowContext(ctx, query, publicID))
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *Repository) GetOrderItemsForAdmin(ctx context.Context, orderID int64) ([]AdminOrderItem, error) {
	query := `
		SELECT oi.public_id, oi.product_name_snapshot, p.public_id, v.public_id,
		       v.color, COALESCE(v.size, ''), v.image_url,
		       oi.quantity, oi.unit_price, oi.total_price
		FROM order_items oi
		JOIN product_variants v ON v.id = oi.variant_id
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = $1
		ORDER BY oi.id
	`

	rows, err := r.db.QueryContext(ctx, query, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]AdminOrderItem, 0)
	for rows.Next() {
		var i AdminOrderItem
		if err := rows.Scan(&i.ItemID, &i.ProductName, &i.ProductPublicID, &i.VariantPublicID,
			&i.Color, &i.Size, &i.ImageURL, &i.Quantity, &i.UnitPrice, &i.TotalPrice); err != nil {
			return nil, err
		}
		items = append(items, i)
	}

	return items, rows.Err()
}

func (r *Repository) GetOrderPaymentsForAdmin(ctx context.Context, orderID int64) ([]AdminOrderPayment, error) {
	query := `
		SELECT provider_reference, status, amount, currency, paid_at, created_at
		FROM payments
		WHERE order_id = $1
		ORDER BY created_at
	`

	rows, err := r.db.QueryContext(ctx, query, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	payments := make([]AdminOrderPayment, 0)
	for rows.Next() {
		var p AdminOrderPayment
		var paidAt sql.NullTime
		if err := rows.Scan(&p.Reference, &p.Status, &p.Amount, &p.Currency, &paidAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		if paidAt.Valid {
			p.PaidAt = &paidAt.Time
		}
		payments = append(payments, p)
	}

	return payments, rows.Err()
}

// UpdateDeliveryStatus moves a paid order from one delivery status to
// another and sets delivered_at when it arrives. The WHERE guard makes it a
// compare-and-set: it returns false if the order is not paid or is no
// longer in status from, because another admin changed it first.
func (r *Repository) UpdateDeliveryStatus(ctx context.Context, orderID int64, from, to DeliveryStatus) (bool, error) {
	query := `
		UPDATE orders
		SET delivery_status = $3::text,
		    delivered_at = CASE WHEN $3::text = 'delivered' THEN NOW() ELSE delivered_at END,
		    updated_at = NOW()
		WHERE id = $1 AND delivery_status = $2 AND payment_status = 'success'
	`

	res, err := r.db.ExecContext(ctx, query, orderID, string(from), string(to))
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// LockOrderForCancel reads an order's statuses and locks its row until the
// transaction ends, so a payment or the expiry job can't change it while it
// is being cancelled. It returns sql.ErrNoRows if there is no such order.
func (r *Repository) LockOrderForCancel(ctx context.Context, publicID string) (id int64, paymentStatus, deliveryStatus string, err error) {
	err = r.db.QueryRowContext(ctx, `
		SELECT id, payment_status, delivery_status
		FROM orders
		WHERE public_id = $1
		FOR UPDATE
	`, publicID).Scan(&id, &paymentStatus, &deliveryStatus)
	return id, paymentStatus, deliveryStatus, err
}

// CancelOrder marks an order cancelled by an admin and records that its
// stock is being released. An unpaid order also stops waiting for payment.
// The guard matches the checks in Service.CancelOrder; it returns false if
// the order changed in between. Release the stock in the same transaction.
func (r *Repository) CancelOrder(ctx context.Context, orderID int64, reason string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders
		SET delivery_status   = 'cancelled',
		    payment_status    = CASE WHEN payment_status = 'pending' THEN 'failed' ELSE payment_status END,
		    stock_released_at = NOW(),
		    cancelled_at      = NOW(),
		    cancel_reason     = $2,
		    updated_at        = NOW()
		WHERE id = $1
		  AND payment_status IN ('pending', 'success')
		  AND delivery_status IN ('stitching', 'yarn_ready', 'tangled')
	`, orderID, reason)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

func (r *Repository) GetOrderRefundsForAdmin(ctx context.Context, orderID int64) ([]AdminOrderRefund, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT r.public_id, p.provider_reference, r.amount, r.currency, r.status, r.reason,
		       COALESCE(r.last_error, ''), r.processed_at, r.created_at
		FROM refunds r
		JOIN payments p ON p.id = r.payment_id
		WHERE r.order_id = $1
		ORDER BY r.created_at
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	refunds := make([]AdminOrderRefund, 0)
	for rows.Next() {
		var f AdminOrderRefund
		var processedAt sql.NullTime
		if err := rows.Scan(&f.RefundID, &f.PaymentReference, &f.Amount, &f.Currency, &f.Status, &f.Reason,
			&f.LastError, &processedAt, &f.CreatedAt); err != nil {
			return nil, err
		}
		if processedAt.Valid {
			f.ProcessedAt = &processedAt.Time
		}
		refunds = append(refunds, f)
	}
	return refunds, rows.Err()
}
