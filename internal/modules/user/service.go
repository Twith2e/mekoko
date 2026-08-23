package user

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetProfile(ctx context.Context, pid string) (*domain.User, error) {
	user, err := s.repo.GetProfile(ctx, pid)
	if err != nil {
		log.Println("GetProfile: %w", err)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, appErr.ErrProfileNotFound
		}
		return nil, appErr.ErrFindingUser
	}
	return user, nil
}
