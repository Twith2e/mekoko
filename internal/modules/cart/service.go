package cart

import (
	"context"
	"database/sql"
	"errors"
	"log"
	appErr "mekoko/internal/errors"

	"github.com/google/uuid"
)

type Service struct {
	repo        *Repository
	db          *sql.DB
	userService UserService
}

func NewService(repo *Repository, db *sql.DB, userService UserService) *Service {
	return &Service{repo: repo, db: db, userService: userService}
}

func (s *Service) AddToCart(ctx context.Context, userPublicID string, payload AddToCartRequest) error {
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		return err
	}

	variantID, unitPrice, err := s.repo.FindVariantPrice(ctx, payload.VariantID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// No such variant, or it has been archived.
			return appErr.ErrItemUnavailable
		}
		log.Printf("failed to look up variant %s: %v", payload.VariantID, err)
		return err
	}

	cartItemPublicID := uuid.NewString()

	if err := s.repo.AddToCart(ctx, cartItemPublicID, user.ID, variantID, unitPrice, payload.Quantity); err != nil {
		return err
	}
	return nil
}

func (s *Service) FetchAllCartItems(ctx context.Context, userPublicID string) ([]CartForUI, error) {
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		return nil, err
	}

	cartItems, err := s.repo.FetchAllCartItems(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	// Prices are stored in kobo; the API returns naira, like the product
	// endpoints do.
	for i := range cartItems {
		cartItems[i].UnitPriceAtSelection /= 100
	}

	return cartItems, nil
}

func (s *Service) RemoveFromCart(ctx context.Context, userPublicID string, cartItemID string) error {
	user, err := s.userService.GetProfile(ctx, userPublicID)
	if err != nil {
		return err
	}

	if err := s.repo.RemoveFromCart(ctx, cartItemID, user.ID); err != nil {
		return err
	}
	return nil
}
