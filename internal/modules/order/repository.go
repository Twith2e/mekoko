package order

import (
	"context"
	"database/sql"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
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

func (r *Repository) FetchProducts(ctx context.Context, variantIDs []string) ([]NewOrderDetails, error) {
	query := `
		SELECT p.id, p.name, p.discount_percentage, p.base_price,
		       v.id, v.public_id, v.stock_quantity
		FROM products p
		JOIN product_variants v ON p.id = v.product_id
		WHERE v.public_id = ANY($1)
	`
	rows, err := r.db.QueryContext(ctx, query, variantIDs)
	if err != nil {
		return nil, err
	}

	orderProducts := make([]NewOrderDetails, 0)
	for rows.Next() {
		var o NewOrderDetails
		if err := rows.Scan(&o.ProductID, &o.ProductName, &o.DiscountPercentage, &o.BasePrice, &o.VariantID, &o.VariantPublicID, &o.StockQuantity); err != nil {
			return nil, err
		}
		orderProducts = append(orderProducts, o)
	}

	return orderProducts, nil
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
func (r *Repository) DecrementVariantStock(ctx context.Context, variantPublicID string, quantity int64) (bool, error) {
	query := `
		UPDATE product_variants
		SET stock_quantity = stock_quantity - $1
		WHERE public_id = $2 AND stock_quantity >= $1
	`

	res, err := r.db.ExecContext(ctx, query, quantity, variantPublicID)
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

// ListOrdersByUserID returns a page of orders for a user, newest first, plus
// the total count for pagination.
func (r *Repository) ListOrdersByUserID(ctx context.Context, userID int64, limit, offset int) ([]domain.Order, int64, error) {
	query := `
		SELECT id, public_id, user_id, subtotal, total_amount, delivery_fee, delivery_status, payment_status, currency, recipient_name, phone, address_line1, address_line2, city, state, postal_code, country, discount_amount, ordered_at, delivered_at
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
		SELECT id, public_id, user_id, subtotal, total_amount, delivery_fee, delivery_status, payment_status, currency, recipient_name, phone, address_line1, address_line2, city, state, postal_code, country, discount_amount, ordered_at, delivered_at FROM orders WHERE public_id = $1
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
