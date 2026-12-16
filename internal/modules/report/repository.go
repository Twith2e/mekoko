package report

import (
	"context"
	"database/sql"
	"time"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// A sale is an order that was paid for and not cancelled. Amounts are in
// kobo. Orders count on the day they were placed, in Nigerian time.
const saleCondition = `
	o.payment_status = 'success'
	AND o.delivery_status <> 'cancelled'
	AND o.ordered_at >= $1 AND o.ordered_at < $2
`

func (r *Repository) Totals(ctx context.Context, from, to time.Time) (Totals, error) {
	query := `
		SELECT COUNT(*),
		       COALESCE(SUM(o.total_amount), 0),
		       COALESCE(SUM(o.subtotal), 0),
		       COALESCE(SUM(o.delivery_fee), 0),
		       COALESCE(SUM(o.discount_amount), 0),
		       COALESCE((SELECT SUM(oi.quantity)
		                 FROM order_items oi
		                 JOIN orders o ON o.id = oi.order_id
		                 WHERE ` + saleCondition + `), 0)
		FROM orders o
		WHERE ` + saleCondition

	var t Totals
	err := r.db.QueryRowContext(ctx, query, from, to).Scan(
		&t.PaidOrders, &t.Revenue, &t.ProductRevenue, &t.DeliveryFees, &t.Discounts, &t.UnitsSold)
	return t, err
}

func (r *Repository) Daily(ctx context.Context, from, to time.Time) ([]DayTotal, error) {
	query := `
		SELECT to_char(o.ordered_at AT TIME ZONE 'Africa/Lagos', 'YYYY-MM-DD') AS day,
		       COUNT(*), SUM(o.total_amount)
		FROM orders o
		WHERE ` + saleCondition + `
		GROUP BY day
		ORDER BY day
	`

	rows, err := r.db.QueryContext(ctx, query, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	days := make([]DayTotal, 0)
	for rows.Next() {
		var d DayTotal
		if err := rows.Scan(&d.Date, &d.Orders, &d.Revenue); err != nil {
			return nil, err
		}
		days = append(days, d)
	}
	return days, rows.Err()
}

// TopProducts ranks products by units sold. It names each product by its
// current name; the order items keep the name it had when sold.
func (r *Repository) TopProducts(ctx context.Context, from, to time.Time, limit int) ([]ProductSales, error) {
	query := `
		SELECT p.public_id, p.name, SUM(oi.quantity), SUM(oi.total_price)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id
		WHERE ` + saleCondition + `
		GROUP BY p.id, p.public_id, p.name
		ORDER BY SUM(oi.quantity) DESC, SUM(oi.total_price) DESC
		LIMIT $3
	`

	rows, err := r.db.QueryContext(ctx, query, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]ProductSales, 0)
	for rows.Next() {
		var p ProductSales
		if err := rows.Scan(&p.ProductID, &p.Name, &p.UnitsSold, &p.Revenue); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

// FulfilmentCounts counts paid orders in each delivery status, across all
// time, so the admin sees what is still waiting to be made or shipped.
func (r *Repository) FulfilmentCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT delivery_status, COUNT(*)
		FROM orders
		WHERE payment_status = 'success'
		GROUP BY delivery_status
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int64{}
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		counts[status] = n
	}
	return counts, rows.Err()
}

// LowStock lists active variants of active products with at most threshold
// units left, emptiest first.
func (r *Repository) LowStock(ctx context.Context, threshold int64) ([]LowStockVariant, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.public_id, p.name, v.public_id, v.color, COALESCE(v.size, ''), v.stock_quantity
		FROM product_variants v
		JOIN products p ON p.id = v.product_id
		WHERE v.is_active AND p.is_active AND v.stock_quantity <= $1
		ORDER BY v.stock_quantity, p.name, v.color
		LIMIT 100
	`, threshold)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	variants := make([]LowStockVariant, 0)
	for rows.Next() {
		var v LowStockVariant
		if err := rows.Scan(&v.ProductID, &v.ProductName, &v.VariantID, &v.Color, &v.Size, &v.StockQuantity); err != nil {
			return nil, err
		}
		variants = append(variants, v)
	}
	return variants, rows.Err()
}
