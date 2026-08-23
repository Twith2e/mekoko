package cart

import (
	"context"
	"mekoko/internal/domain"
)

type UserService interface {
	GetProfile(ctx context.Context, pid string) (*domain.User, error)
}
