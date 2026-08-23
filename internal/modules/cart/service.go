package cart

import (
	"context"
	"database/sql"
	"log"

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

	productVariant, err := s.repo.FindProductVariantByPublicID(ctx, payload.VariantID)
	if err != nil {
		return err
	}

	cartItemPublicID := uuid.NewString()

	if err := s.repo.AddToCart(ctx, cartItemPublicID, user.ID, productVariant.ID, payload.UnitPriceAtSelection, payload.Quantity); err != nil {
		return err
	}
	return nil
}

func (s *Service) FetchAllCartItems(ctx context.Context, userPublicID string) ([]CartForUI, error) {
	log.Printf("pid from service: %s", userPublicID)
	user, err := s.repo.FindUserByPublicID(ctx, userPublicID)
	if err != nil {
		return nil, err
	}

	cartItems, err := s.repo.FetchAllCartItems(ctx, user.ID)
	if err != nil {
		return nil, err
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
