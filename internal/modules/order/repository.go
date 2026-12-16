package order

import (
	"context"
	"database/sql"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
	"time"

	"github.com/lib/pq"
)

type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Repository struct {
	db DBTX
}

func NewRepository(db DBTX) *Repository {
	return &Repository{db: db}
}

func (r *Repository) WithTX(db *sql.Tx) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindUserByPublicID(ctx context.Context, publicID string) (*domain.User, error) {
	query := `
		SELECT id, public_id, email, password_hash
		FROM users
		WHERE public_id = $1
	`

	var user domain.User
	err := r.db.QueryRowContext(ctx, query, publicID).Scan(&user.ID, &user.UUID, &user.Email, &user.PasswordHash)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("Could not find user by email: %s\n", err)
			return nil, appErr.ErrProfileNotFound
		}
		log.Printf("Failed to find user row: %s\n", err)
		return nil, appErr.ErrFindingUser
	}

	return &user, nil
}

// LockVariantsForOrder reads the variants being ordered, with their prices,
// and locks the variant rows until the transaction ends. Must run inside a
// transaction. Rows are locked in id order so two checkouts that share
// variants always lock them in the same order and cannot deadlock.
func (r *Repository) LockVariantsForOrder(ctx context.Context, variantPublicIDs []string) ([]NewOrderDetails, error) {
	query := `
		SELECT p.id, p.name, p.discount_percentage, p.base_price,
		       v.id, v.public_id, v.stock_quantity
		FROM product_variants v
		JOIN products p ON p.id = v.product_id
		WHERE v.public_id = ANY($1) AND v.is_active AND p.is_active
		ORDER BY v.id
		FOR UPDATE OF v
	`
	rows, err := r.db.QueryContext(ctx, query, pq.Array(variantPublicIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orderProducts := make([]NewOrderDetails, 0, len(variantPublicIDs))
	for rows.Next() {
		var o NewOrderDetails
		if err := rows.Scan(&o.ProductID, &o.ProductName, &o.DiscountPercentage, &o.BasePrice, &o.VariantID, &o.VariantPublicID, &o.StockQuantity); err != nil {
			return nil, err
		}
		orderProducts = append(orderProducts, o)
	}

	return orderProducts, rows.Err()
}

// LockOrderVariants locks the variant rows of an order's items, in id order,
// before their stock is changed. This keeps the same lock order as checkout,
// so expiring or reviving an order cannot deadlock with a checkout.
func (r *Repository) LockOrderVariants(ctx context.Context, orderID int64) error {
	query := `
		SELECT id
		FROM product_variants
		WHERE id IN (SELECT variant_id FROM order_items WHERE order_id = $1)
		ORDER BY id
		FOR UPDATE
	`

	rows, err := r.db.QueryContext(ctx, query, orderID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
	}
	return rows.Err()
}

// ClearCartForOrder removes the order's variants from its owner's cart. Run
// it when the order is paid.
func (r *Repository) ClearCartForOrder(ctx context.Context, orderID int64) error {
	query := `
		DELETE FROM cart_items c
		USING orders o, order_items oi
		WHERE o.id = $1
		  AND oi.order_id = o.id
		  AND c.user_id = o.user_id
		  AND c.variant_id = oi.variant_id
	`

	_, err := r.db.ExecContext(ctx, query, orderID)
	return err
}

func (r *Repository) CreateOrder(ctx context.Context, order CreateOrder) (*domain.Order, error) {
	query := `
		INSERT INTO orders (public_id, user_id, subtotal, total_amount, delivery_fee, delivery_status, payment_status, currency, discount_amount, recipient_name, phone, address_line1, address_line2, city, state, postal_code, country)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		RETURNING id, public_id, user_id, subtotal, total_amount, delivery_fee, delivery_status, payment_status, currency, discount_amount, recipient_name, phone, address_line1, address_line2, city, state, postal_code, country
	`
	var createdOrder domain.Order

	err := r.db.QueryRowContext(ctx, query, order.OrderPublicID, order.UserID, order.Subtotal, order.TotalAmount, order.DeliveryFee, order.DeliveryStatus, order.PaymentStatus, order.Currency, order.DiscountAmount, order.RecipientName, order.Phone, order.FirstAddress, order.SecondAddress, order.City, order.State, order.PostalCode, order.Country).Scan(&createdOrder.ID, &createdOrder.PublicID, &createdOrder.UserID, &createdOrder.Subtotal, &createdOrder.TotalAmount, &createdOrder.DeliveryFee, &createdOrder.DeliveryStatus, &createdOrder.PaymentStatus, &createdOrder.Currency, &createdOrder.DiscountAmount, &createdOrder.RecipientName, &createdOrder.Phone, &createdOrder.FirstAddress, &createdOrder.SecondAddress, &createdOrder.City, &createdOrder.State, &createdOrder.PostalCode, &createdOrder.Country)
	if err != nil {
		return nil, err
	}

	return &createdOrder, nil
}

func (r *Repository) CreateOrderItem(ctx context.Context, orderID int64, unitPrice, totalPrice, variantID, productID, quantity int64, orderItemPublicID, productName string) error {
	query := `
		INSERT INTO order_items (public_id, order_id, product_id, variant_id, quantity, unit_price, total_price, product_name_snapshot)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	if _, err := r.db.ExecContext(ctx, query, orderItemPublicID, orderID, productID, variantID, quantity, unitPrice, totalPrice, productName); err != nil {
		return err
	}

	return nil
}

// DecrementVariantStock atomically reserves `quantity` units of a variant. The
// `stock_quantity >= $1` guard is evaluated under the row lock the UPDATE takes,
// so two concurrent orders for the last unit cannot both succeed. Returns false
// (with no error) when there was not enough stock, so the caller can roll the
// transaction back and report an out-of-stock error.
func (r *Repository) DecrementVariantStock(ctx context.Context, variantID int64, quantity int64) (bool, error) {
	query := `
		UPDATE product_variants
		SET stock_quantity = stock_quantity - $1, updated_at = NOW()
		WHERE id = $2 AND stock_quantity >= $1
	`

	res, err := r.db.ExecContext(ctx, query, quantity, variantID)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// UpdatePaymentStatusByID atomically transitions an order's payment_status
// away from "pending". The WHERE guard means a redelivered webhook, the
// callback path, and the reconciliation job can all call this for the same
// order and only the first one actually applies the change — RowsAffected==0
// means someone else already finalized it, which the caller should treat as
// a no-op, not an error.
func (r *Repository) UpdatePaymentStatusByID(ctx context.Context, orderID int64, status PaymentStatus) (bool, error) {
	query := `
		UPDATE orders
		SET payment_status = $1, updated_at = NOW()
		WHERE id = $2 AND payment_status = 'pending'
	`

	res, err := r.db.ExecContext(ctx, query, status, orderID)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// FindExpiredPendingOrderIDs returns up to limit orders that are still
// awaiting payment and were placed before cutoff, oldest first.
func (r *Repository) FindExpiredPendingOrderIDs(ctx context.Context, cutoff time.Time, limit int) ([]int64, error) {
	query := `
		SELECT id
		FROM orders
		WHERE payment_status = 'pending' AND ordered_at < $1
		ORDER BY ordered_at
		LIMIT $2
	`

	rows, err := r.db.QueryContext(ctx, query, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	return ids, rows.Err()
}

// ExpireOrder cancels an order that is still pending and records that its
// stock is being released. It returns false when the order is no longer
// pending: it was paid, or another run expired it first. In that case the
// caller must not release stock.
func (r *Repository) ExpireOrder(ctx context.Context, orderID int64) (bool, error) {
	query := `
		UPDATE orders
		SET payment_status = 'failed',
		    delivery_status = 'cancelled',
		    stock_released_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND payment_status = 'pending'
	`

	res, err := r.db.ExecContext(ctx, query, orderID)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// ReleaseOrderStock puts every unit on the order back into stock. Call it
// only in the same transaction as a successful ExpireOrder, so each order's
// stock is released at most once.
func (r *Repository) ReleaseOrderStock(ctx context.Context, orderID int64) error {
	query := `
		UPDATE product_variants v
		SET stock_quantity = v.stock_quantity + oi.quantity,
		    updated_at = NOW()
		FROM (
			SELECT variant_id, SUM(quantity) AS quantity
			FROM order_items
			WHERE order_id = $1
			GROUP BY variant_id
		) AS oi
		WHERE v.id = oi.variant_id
	`

	_, err := r.db.ExecContext(ctx, query, orderID)
	return err
}

// ReviveExpiredOrder marks an expired order as paid. Used when a payment
// succeeds after the order expired. It returns false unless the order
// expired on its own: an order an admin cancelled stays cancelled. Call it
// in the same transaction as ReserveOrderStock, and roll back if the stock
// cannot be taken again.
func (r *Repository) ReviveExpiredOrder(ctx context.Context, orderID int64) (bool, error) {
	query := `
		UPDATE orders
		SET payment_status = 'success',
		    delivery_status = 'stitching',
		    stock_released_at = NULL,
		    updated_at = NOW()
		WHERE id = $1 AND payment_status = 'failed' AND stock_released_at IS NOT NULL
		  AND cancelled_at IS NULL
	`

	res, err := r.db.ExecContext(ctx, query, orderID)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// ReserveOrderStock takes the order's units out of stock again, using the
// same guard as DecrementVariantStock. It returns false if any variant is
// short; the caller must then roll back, because the variants that did
// have enough were already decremented.
func (r *Repository) ReserveOrderStock(ctx context.Context, orderID int64) (bool, error) {
	query := `
		WITH needed AS (
			SELECT variant_id, SUM(quantity) AS quantity
			FROM order_items
			WHERE order_id = $1
			GROUP BY variant_id
		), reserved AS (
			UPDATE product_variants v
			SET stock_quantity = v.stock_quantity - n.quantity,
			    updated_at = NOW()
			FROM needed n
			WHERE v.id = n.variant_id AND v.stock_quantity >= n.quantity
			RETURNING v.id
		)
		SELECT (SELECT COUNT(*) FROM needed), (SELECT COUNT(*) FROM reserved)
	`

	var needed, reserved int64
	if err := r.db.QueryRowContext(ctx, query, orderID).Scan(&needed, &reserved); err != nil {
		return false, err
	}

	return needed == reserved, nil
}

// ListOrdersByUserID returns a page of orders for a user, newest first, plus
// the total count for pagination.
func (r *Repository) ListOrdersByUserID(ctx context.Context, userID int64, limit, offset int) ([]domain.Order, int64, error) {
	query := `
		SELECT id, public_id, user_id, subtotal, total_amount, delivery_fee, delivery_status, payment_status, currency, recipient_name, phone, address_line1, COALESCE(address_line2, ''), city, state, postal_code, country, COALESCE(discount_amount, 0), ordered_at, delivered_at
		FROM orders
		WHERE user_id = $1
		ORDER BY ordered_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := r.db.QueryContext(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	orders := make([]domain.Order, 0)
	for rows.Next() {
		var order domain.Order
		if err := rows.Scan(&order.ID, &order.PublicID, &order.UserID, &order.Subtotal, &order.TotalAmount, &order.DeliveryFee, &order.DeliveryStatus, &order.PaymentStatus, &order.Currency, &order.RecipientName, &order.Phone, &order.FirstAddress, &order.SecondAddress, &order.City, &order.State, &order.PostalCode, &order.Country, &order.DiscountAmount, &order.OrderedAt, &order.DeliveredAt); err != nil {
			return nil, 0, err
		}
		orders = append(orders, order)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var count int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE user_id = $1`, userID).Scan(&count); err != nil {
		return nil, 0, err
	}

	return orders, count, nil
}

func (r *Repository) GetOrderByPublicID(ctx context.Context, publicID string) (*domain.Order, error) {
	query := `
		SELECT id, public_id, user_id, subtotal, total_amount, delivery_fee, delivery_status, payment_status, currency, recipient_name, phone, address_line1, COALESCE(address_line2, ''), city, state, postal_code, country, COALESCE(discount_amount, 0), ordered_at, delivered_at FROM orders WHERE public_id = $1
	`

	row := r.db.QueryRowContext(ctx, query, publicID)
	if row.Err() != nil {
		return nil, row.Err()
	}

	var order domain.Order
	if err := row.Scan(&order.ID, &order.PublicID, &order.UserID, &order.Subtotal, &order.TotalAmount, &order.DeliveryFee, &order.DeliveryStatus, &order.PaymentStatus, &order.Currency, &order.RecipientName, &order.Phone, &order.FirstAddress, &order.SecondAddress, &order.City, &order.State, &order.PostalCode, &order.Country, &order.DiscountAmount, &order.OrderedAt, &order.DeliveredAt); err != nil {
		return nil, err
	}

	return &order, nil
}
