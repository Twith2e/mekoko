package product

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
	"strings"

	"github.com/google/uuid"
)

type Service struct {
	repo *Repository
	db   *sql.DB
}

func NewService(repo *Repository, db *sql.DB) *Service {
	return &Service{repo: repo, db: db}
}

// AddProducts creates a product and its variants in one transaction.
// payload.BasePrice is in naira.
func (s *Service) AddProducts(ctx context.Context, payload AddProductsRequest) error {
	slug, err := s.uniqueSlug(ctx, payload.Name)
	if err != nil {
		log.Printf("failed to choose a slug for %q: %v", payload.Name, err)
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	txRepo := s.repo.WithTx(tx)

	storedProduct, err := txRepo.AddProduct(ctx, NewProduct{
		PublicID:           uuid.NewString(),
		Name:               strings.TrimSpace(payload.Name),
		Description:        strings.TrimSpace(payload.Description),
		BasePrice:          payload.BasePrice * 100,
		DiscountPercentage: payload.DiscountPercentage,
		Slug:               slug,
	})
	if err != nil {
		log.Printf("failed to add product %q: %v", payload.Name, err)
		return err
	}

	for _, variant := range payload.Variants {
		err := txRepo.AddProductVariant(ctx, NewVariant{
			PublicID:      uuid.NewString(),
			ProductID:     storedProduct.ID,
			Color:         strings.TrimSpace(variant.Color),
			StockQuantity: variant.StockQuantity,
			Size:          strings.TrimSpace(variant.Size),
			ImageURL:      variant.ImageURL,
		})
		if err != nil {
			if uniqueViolationOn(err, variantColorConstraint) {
				return appErr.ErrVariantExists
			}
			log.Printf("failed to add variant to product %q: %v", payload.Name, err)
			return err
		}
	}

	return tx.Commit()
}

// uniqueSlug returns the name's slug, with a short random suffix if another
// product already has it. Two admins adding the same name at the same moment
// could still collide; the unique constraint then rejects the second.
func (s *Service) uniqueSlug(ctx context.Context, name string) (string, error) {
	slug := Slugify(name)
	if slug == "" {
		slug = "product"
	}

	for attempt := 0; attempt < 5; attempt++ {
		candidate := slug
		if attempt > 0 {
			candidate = slug + "-" + uuid.NewString()[:6]
		}

		exists, err := s.repo.SlugExists(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}

	return slug + "-" + uuid.NewString()[:8], nil
}

func (s *Service) GetProductsWithFilter(ctx context.Context, limit, offset int, filter Filter) (products []domain.Product, count int64, err error) {
	products, count, err = s.repo.GetProductsWithFilter(ctx, limit, offset, filter)
	if err != nil {
		log.Printf("Error fetching products: %v", err)
		return nil, 0, err
	}
	return products, count, nil
}

// GetProductsForAdmin lists every product, archived ones included.
func (s *Service) GetProductsForAdmin(ctx context.Context, limit, offset int) ([]domain.Product, int64, error) {
	products, count, err := s.repo.GetProductsForAdmin(ctx, limit, offset)
	if err != nil {
		log.Printf("failed to list products for admin: %v", err)
		return nil, 0, err
	}
	return products, count, nil
}

func (s *Service) GetProductByPublicID(ctx context.Context, publicID string) (*domain.Product, error) {
	return notFoundAsProductError(s.repo.GetProductByPublicID(ctx, publicID))
}

func (s *Service) GetProductBySlug(ctx context.Context, slug string) (*domain.Product, error) {
	return notFoundAsProductError(s.repo.GetProductBySlug(ctx, slug))
}

func (s *Service) GetProductForAdmin(ctx context.Context, publicID string) (*domain.Product, error) {
	return notFoundAsProductError(s.repo.GetProductForAdmin(ctx, publicID))
}

func notFoundAsProductError(product *domain.Product, err error) (*domain.Product, error) {
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, appErr.ErrProductNotFound
		}
		log.Printf("failed to fetch product: %v", err)
		return nil, err
	}
	return product, nil
}

// UpdateProduct changes the fields set in payload. Prices are in naira.
func (s *Service) UpdateProduct(ctx context.Context, publicID string, payload UpdateProductRequest) (*domain.Product, error) {
	update := ProductUpdate{
		Name:               trimmed(payload.Name),
		Description:        trimmed(payload.Description),
		DiscountPercentage: payload.DiscountPercentage,
		IsActive:           payload.IsActive,
	}
	if payload.BasePrice != nil {
		kobo := *payload.BasePrice * 100
		update.BasePrice = &kobo
	}

	if update == (ProductUpdate{}) {
		return nil, appErr.ErrInvalidRequestBody
	}
	if (update.Name != nil && *update.Name == "") || (update.Description != nil && *update.Description == "") {
		return nil, appErr.ErrInvalidRequestBody
	}

	found, err := s.repo.UpdateProduct(ctx, publicID, update)
	if err != nil {
		log.Printf("failed to update product %s: %v", publicID, err)
		return nil, err
	}
	if !found {
		return nil, appErr.ErrProductNotFound
	}

	return s.GetProductForAdmin(ctx, publicID)
}

// ArchiveProduct hides a product from the shop. It is not deleted, because
// past orders refer to it; set is_active back to true to restore it.
func (s *Service) ArchiveProduct(ctx context.Context, publicID string) error {
	inactive := false
	_, err := s.UpdateProduct(ctx, publicID, UpdateProductRequest{IsActive: &inactive})
	return err
}

// AddVariant adds a variant to an existing product.
func (s *Service) AddVariant(ctx context.Context, productPublicID string, variant Variant) (*domain.Product, error) {
	productID, err := s.findProductID(ctx, productPublicID)
	if err != nil {
		return nil, err
	}

	err = s.repo.AddProductVariant(ctx, NewVariant{
		PublicID:      uuid.NewString(),
		ProductID:     productID,
		Color:         strings.TrimSpace(variant.Color),
		Size:          strings.TrimSpace(variant.Size),
		ImageURL:      variant.ImageURL,
		StockQuantity: variant.StockQuantity,
	})
	if err != nil {
		if uniqueViolationOn(err, variantColorConstraint) {
			return nil, appErr.ErrVariantExists
		}
		log.Printf("failed to add variant to product %s: %v", productPublicID, err)
		return nil, err
	}

	return s.GetProductForAdmin(ctx, productPublicID)
}

// UpdateVariant changes the fields set in payload and applies its stock
// change.
func (s *Service) UpdateVariant(ctx context.Context, productPublicID, variantPublicID string, payload UpdateVariantRequest) (*domain.Product, error) {
	update := VariantUpdate{
		Color:      trimmed(payload.Color),
		Size:       trimmed(payload.Size),
		ImageURL:   payload.ImageURL,
		IsActive:   payload.IsActive,
		StockDelta: payload.StockDelta,
	}
	if update == (VariantUpdate{}) {
		return nil, appErr.ErrInvalidRequestBody
	}
	if update.Color != nil && *update.Color == "" {
		return nil, appErr.ErrInvalidRequestBody
	}

	productID, err := s.findProductID(ctx, productPublicID)
	if err != nil {
		return nil, err
	}

	updated, err := s.repo.UpdateVariant(ctx, productID, variantPublicID, update)
	if err != nil {
		if uniqueViolationOn(err, variantColorConstraint) {
			return nil, appErr.ErrVariantExists
		}
		log.Printf("failed to update variant %s: %v", variantPublicID, err)
		return nil, err
	}
	if !updated {
		exists, err := s.repo.VariantExists(ctx, productID, variantPublicID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, appErr.ErrVariantNotFound
		}
		return nil, appErr.ErrStockWouldGoNegative
	}

	return s.GetProductForAdmin(ctx, productPublicID)
}

func (s *Service) findProductID(ctx context.Context, publicID string) (int64, error) {
	id, err := s.repo.FindProductIDByPublicID(ctx, publicID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, appErr.ErrProductNotFound
		}
		log.Printf("failed to find product %s: %v", publicID, err)
		return 0, err
	}
	return id, nil
}

func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
