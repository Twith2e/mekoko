package cart

import (
	"context"
	"database/sql"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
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

func WithTx(db *sql.Tx) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindUserByPublicID(ctx context.Context, userPublicID string) (*domain.User, error) {
	query := `
		SELECT id, public_id, email, password_hash
		FROM users
		WHERE public_id = $1
	`

	var user domain.User
	err := r.db.QueryRowContext(ctx, query, userPublicID).Scan(&user.ID, &user.UUID, &user.Email, &user.PasswordHash)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("Could not find user by public id: %s\n", err)
			return nil, appErr.ErrFindingUser
		}
		log.Printf("Failed to find user row: %s\n", err)
		return nil, appErr.ErrFindingUser
	}

	return &user, nil
}

func (r *Repository) FindProductVariantByPublicID(ctx context.Context, variantPublicID string) (*domain.ProductVariant, error) {
	query := `
		SELECT id, public_id, product_id, color, size, stock_quantity
		FROM product_variants
		WHERE public_id = $1
	`

	var productVariant domain.ProductVariant
	if err := r.db.QueryRowContext(ctx, query, variantPublicID).Scan(&productVariant.ID, &productVariant.PublicID, &productVariant.ProductID, &productVariant.Color, &productVariant.Size, &productVariant.StockQuantity); err != nil {
		return nil, err
	}

	return &productVariant, nil
}

// MaxCartQuantity matches the checkout limit per variant.
const MaxCartQuantity = 20

// FindVariantPrice returns a variant's internal id and its current unit price
// in kobo after discount, using the same rounding as checkout. Archived
// products and variants are not found, so they can't be added to a cart.
func (r *Repository) FindVariantPrice(ctx context.Context, variantPublicID string) (int64, int64, error) {
	query := `
		SELECT v.id, p.base_price * (100 - p.discount_percentage) / 100
		FROM product_variants v
		JOIN products p ON p.id = v.product_id
		WHERE v.public_id = $1 AND v.is_active AND p.is_active
	`

	var variantID, unitPrice int64
	err := r.db.QueryRowContext(ctx, query, variantPublicID).Scan(&variantID, &unitPrice)
	return variantID, unitPrice, err
}

func (r *Repository) AddToCart(ctx context.Context, cartPublic_id string, user_id, variant_id, unit_price_at_selection, quantity int64) error {
	query := `
		INSERT INTO cart_items (public_id, user_id, variant_id, unit_price_at_selection, quantity)
		VALUES ($1, $2, $3, $4, LEAST($5::bigint, $6::bigint))
		ON CONFLICT (user_id, variant_id)
		DO UPDATE SET
			quantity = LEAST(cart_items.quantity + EXCLUDED.quantity, $6::bigint),
			unit_price_at_selection = EXCLUDED.unit_price_at_selection,
			updated_at = NOW()
	`

	if _, err := r.db.ExecContext(ctx, query, cartPublic_id, user_id, variant_id, unit_price_at_selection, quantity, MaxCartQuantity); err != nil {
		log.Printf("failed to add variant %d to cart for user %d: %v", variant_id, user_id, err)
		return err
	}

	return nil
}

func (r *Repository) FetchAllCartItems(ctx context.Context, user_id int64) ([]CartForUI, error) {
	query := `
		SELECT cart_items.public_id, product_variants.public_id, cart_items.quantity, cart_items.unit_price_at_selection, product_variants.image_url, product_variants.color, products.name
		FROM cart_items
		JOIN product_variants ON cart_items.variant_id = product_variants.id
		JOIN products ON product_variants.product_id = products.id
		WHERE user_id = $1
	`

	carts := make([]CartForUI, 0)

	rows, err := r.db.QueryContext(ctx, query, user_id)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var item CartForUI
		if err := rows.Scan(&item.ID, &item.VariantID, &item.Quantity, &item.UnitPriceAtSelection, &item.ImageURL, &item.Color, &item.Name); err != nil {
			return nil, err
		}
		carts = append(carts, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return carts, nil
}

func (r *Repository) RemoveFromCart(ctx context.Context, cartItemID string, userID int64) error {
	query := `
		DELETE FROM cart_items
		WHERE public_id = $1 AND user_id = $2
	`
	if _, err := r.db.ExecContext(ctx, query, cartItemID, userID); err != nil {
		return err
	}
	return nil
}
