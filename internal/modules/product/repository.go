package product

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"mekoko/internal/domain"
	"strings"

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
	return &Repository{
		db: db,
	}
}

func (r *Repository) WithTx(db *sql.Tx) *Repository {
	return &Repository{db: db}
}

// All prices in this file are in kobo, as stored. Handlers convert to naira.

func (r *Repository) AddProduct(ctx context.Context, newProduct NewProduct) (*domain.Product, error) {
	query := `
		INSERT INTO products (public_id, name, description, discount_percentage, base_price, slug)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, public_id, name, description, discount_percentage, base_price, slug
	`
	var product domain.Product

	if err := r.db.QueryRowContext(ctx, query, newProduct.PublicID, newProduct.Name, newProduct.Description, newProduct.DiscountPercentage, newProduct.BasePrice, newProduct.Slug).Scan(&product.ID, &product.PublicID, &product.Name, &product.Description, &product.DiscountPercentage, &product.BasePrice, &product.Slug); err != nil {
		return nil, err
	}

	return &product, nil
}

func (r *Repository) AddProductVariant(ctx context.Context, newVariant NewVariant) error {
	query := `
		INSERT INTO product_variants (public_id, product_id, color, size, stock_quantity, image_url)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.db.ExecContext(ctx, query, newVariant.PublicID, newVariant.ProductID, newVariant.Color, newVariant.Size, newVariant.StockQuantity, newVariant.ImageURL)

	return err
}

// SlugExists reports whether a product already uses slug.
func (r *Repository) SlugExists(ctx context.Context, slug string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE slug = $1)`, slug).Scan(&exists)
	return exists, err
}

// productColumns is the column list every product read selects, in the
// order scanProductRows expects. The variant columns can be NULL when the
// query LEFT JOINs variants (admin reads show products with none).
const productColumns = `
	p.id, p.public_id, p.name, p.discount_percentage, p.base_price, p.description,
	COALESCE(p.slug, ''), p.is_active,
	v.id, v.public_id, v.color, COALESCE(v.size, ''), v.image_url, v.stock_quantity, v.is_active
`

// scanProductRows groups product×variant rows into products, keeping the
// order the query returned them in.
func scanProductRows(rows *sql.Rows) ([]domain.Product, error) {
	products := make([]domain.Product, 0)
	index := make(map[int64]int)

	for rows.Next() {
		var (
			p             domain.Product
			variantID     sql.NullInt64
			variantPublic sql.NullString
			color         sql.NullString
			size          sql.NullString
			imageURL      sql.NullString
			stock         sql.NullInt64
			variantActive sql.NullBool
		)

		if err := rows.Scan(
			&p.ID, &p.PublicID, &p.Name, &p.DiscountPercentage, &p.BasePrice, &p.Description,
			&p.Slug, &p.IsActive,
			&variantID, &variantPublic, &color, &size, &imageURL, &stock, &variantActive,
		); err != nil {
			return nil, err
		}

		i, seen := index[p.ID]
		if !seen {
			p.Variants = make([]domain.ProductVariant, 0, 1)
			products = append(products, p)
			i = len(products) - 1
			index[p.ID] = i
		}

		if variantID.Valid {
			products[i].Variants = append(products[i].Variants, domain.ProductVariant{
				ID:            variantID.Int64,
				PublicID:      variantPublic.String,
				ProductID:     p.ID,
				Color:         color.String,
				Size:          size.String,
				ImageURL:      imageURL.String,
				StockQuantity: stock.Int64,
				IsActive:      variantActive.Bool,
			})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return products, nil
}

func (r *Repository) queryProducts(ctx context.Context, query string, args ...any) ([]domain.Product, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanProductRows(rows)
}

// productFilterConditions builds the WHERE conditions for the shop's product
// filter. Placeholders start at $firstParam, so the same conditions can be
// used in the page query (after LIMIT and OFFSET) and in the count query.
// Prices in the filter are in naira, as the shop shows them.
func productFilterConditions(filter Filter, firstParam int) ([]string, []any) {
	conditions := []string{"products.is_active"}
	args := []any{}

	next := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", firstParam+len(args)-1)
	}

	if len(filter.Color) > 0 {
		conditions = append(conditions, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM product_variants pv WHERE pv.product_id = products.id AND pv.is_active AND pv.color = ANY(%s))",
			next(pq.Array(filter.Color))))
	}

	if filter.MaxPrice != nil {
		conditions = append(conditions, "products.base_price <= "+next(*filter.MaxPrice*100))
	}

	if filter.MinPrice != nil {
		conditions = append(conditions, "products.base_price >= "+next(*filter.MinPrice*100))
	}

	return conditions, args
}

// GetProductsWithFilter is the shop's product list: active products with
// their active variants, one page of products at a time.
func (r *Repository) GetProductsWithFilter(ctx context.Context, limit int, offset int, filter Filter) ([]domain.Product, int64, error) {
	// orderBy sorts the products subquery; outerOrderBy repeats it on the
	// joined rows. id breaks ties so pages don't overlap.
	var orderBy, outerOrderBy string
	switch strings.TrimSpace(strings.ToLower(string(filter.Order))) {
	case string(FilterPriceASC):
		orderBy, outerOrderBy = "base_price ASC, id ASC", "p.base_price ASC, p.id ASC"
	case string(FilterPriceDESC):
		orderBy, outerOrderBy = "base_price DESC, id ASC", "p.base_price DESC, p.id ASC"
	case string(FilterOldestFirst):
		orderBy, outerOrderBy = "created_at ASC, id ASC", "p.created_at ASC, p.id ASC"
	case string(FilterNewestFirst):
		orderBy, outerOrderBy = "created_at DESC, id DESC", "p.created_at DESC, p.id DESC"
	default:
		orderBy, outerOrderBy = "id ASC", "p.id ASC"
	}

	if limit <= 0 {
		limit = 10
	}

	if offset < 0 {
		offset = 0
	}

	pageConditions, pageArgs := productFilterConditions(filter, 3)
	countConditions, countArgs := productFilterConditions(filter, 1)

	// The page is taken over products (in the subquery), so a page never
	// cuts a product's variants in half. The outer ORDER BY repeats the
	// subquery's order, which the join would otherwise lose.
	query := fmt.Sprintf(`
		SELECT %s
		FROM (
			SELECT * FROM products
			WHERE %s
			ORDER BY %s
			LIMIT $1 OFFSET $2
		) AS p
		JOIN product_variants v ON v.product_id = p.id AND v.is_active
		ORDER BY %s, v.id
	`, productColumns, strings.Join(pageConditions, " AND "), orderBy, outerOrderBy)

	products, err := r.queryProducts(ctx, query, append([]any{limit, offset}, pageArgs...)...)
	if err != nil {
		return nil, 0, err
	}

	var count int64
	countQuery := "SELECT COUNT(*) FROM products WHERE " + strings.Join(countConditions, " AND ")
	if err := r.db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&count); err != nil {
		return nil, 0, err
	}

	return products, count, nil
}

// GetProductsForAdmin lists every product, active or not, newest first, with
// all its variants. Products with no variants are included.
func (r *Repository) GetProductsForAdmin(ctx context.Context, limit, offset int) ([]domain.Product, int64, error) {
	query := `
		SELECT ` + productColumns + `
		FROM (SELECT * FROM products ORDER BY id DESC LIMIT $1 OFFSET $2) AS p
		LEFT JOIN product_variants v ON v.product_id = p.id
		ORDER BY p.id DESC, v.id
	`

	products, err := r.queryProducts(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	var count int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		return nil, 0, err
	}

	return products, count, nil
}

// getOneProduct runs a single-product query and returns sql.ErrNoRows when
// it matched nothing.
func (r *Repository) getOneProduct(ctx context.Context, query string, args ...any) (*domain.Product, error) {
	products, err := r.queryProducts(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return nil, sql.ErrNoRows
	}
	return &products[0], nil
}

// GetProductByPublicID returns an active product with its active variants.
func (r *Repository) GetProductByPublicID(ctx context.Context, publicID string) (*domain.Product, error) {
	return r.getOneProduct(ctx, `
		SELECT `+productColumns+`
		FROM products AS p
		JOIN product_variants v ON v.product_id = p.id AND v.is_active
		WHERE p.public_id = $1 AND p.is_active
		ORDER BY v.id
	`, publicID)
}

// GetProductBySlug returns an active product with its active variants.
func (r *Repository) GetProductBySlug(ctx context.Context, slug string) (*domain.Product, error) {
	return r.getOneProduct(ctx, `
		SELECT `+productColumns+`
		FROM products AS p
		JOIN product_variants v ON v.product_id = p.id AND v.is_active
		WHERE p.slug = $1 AND p.is_active
		ORDER BY v.id
	`, slug)
}

// GetProductForAdmin returns a product whether or not it is active, with all
// of its variants.
func (r *Repository) GetProductForAdmin(ctx context.Context, publicID string) (*domain.Product, error) {
	return r.getOneProduct(ctx, `
		SELECT `+productColumns+`
		FROM products AS p
		LEFT JOIN product_variants v ON v.product_id = p.id
		WHERE p.public_id = $1
		ORDER BY v.id
	`, publicID)
}

// FindProductIDByPublicID returns sql.ErrNoRows if there is no such product.
func (r *Repository) FindProductIDByPublicID(ctx context.Context, publicID string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `SELECT id FROM products WHERE public_id = $1`, publicID).Scan(&id)
	return id, err
}

// UpdateProduct changes the fields that are set in u and leaves the rest
// alone. It returns false if there is no such product.
func (r *Repository) UpdateProduct(ctx context.Context, publicID string, u ProductUpdate) (bool, error) {
	query := `
		UPDATE products
		SET name                = COALESCE($2, name),
		    description         = COALESCE($3, description),
		    base_price          = COALESCE($4, base_price),
		    discount_percentage = COALESCE($5, discount_percentage),
		    is_active           = COALESCE($6, is_active),
		    updated_at          = NOW()
		WHERE public_id = $1
	`

	res, err := r.db.ExecContext(ctx, query, publicID, u.Name, u.Description, u.BasePrice, u.DiscountPercentage, u.IsActive)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// UpdateVariant changes the fields that are set in u and adds u.StockDelta
// to the stock. The guard on stock is checked under the row lock the UPDATE
// takes, so a restock or correction can run while customers are checking
// out. It returns false if the variant doesn't belong to productID, or if
// the change would take stock below zero; VariantExists tells them apart.
func (r *Repository) UpdateVariant(ctx context.Context, productID int64, variantPublicID string, u VariantUpdate) (bool, error) {
	query := `
		UPDATE product_variants
		SET color          = COALESCE($3, color),
		    size           = COALESCE($4, size),
		    image_url      = COALESCE($5, image_url),
		    is_active      = COALESCE($6, is_active),
		    stock_quantity = stock_quantity + COALESCE($7, 0),
		    updated_at     = NOW()
		WHERE product_id = $1 AND public_id = $2
		  AND stock_quantity + COALESCE($7, 0) >= 0
	`

	res, err := r.db.ExecContext(ctx, query, productID, variantPublicID, u.Color, u.Size, u.ImageURL, u.IsActive, u.StockDelta)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

func (r *Repository) VariantExists(ctx context.Context, productID int64, variantPublicID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM product_variants WHERE product_id = $1 AND public_id = $2)`,
		productID, variantPublicID).Scan(&exists)
	return exists, err
}

// uniqueViolationOn reports whether err is Postgres refusing a duplicate on
// the named constraint.
func uniqueViolationOn(err error, constraint string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == constraint
}

const variantColorConstraint = "uq_product_variants_product_color"
