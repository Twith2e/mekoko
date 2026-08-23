package user

import (
	"context"
	"database/sql"
	"log"
	"mekoko/internal/domain"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetProfile(ctx context.Context, pid string) (*domain.User, error) {
	log.Printf("GetProfile: %s", pid)
	query := "SELECT id, public_id, email, first_name, last_name, password_hash, role, created_at FROM users WHERE public_id = $1"
	row := r.db.QueryRowContext(ctx, query, pid)
	var user domain.User
	err := row.Scan(&user.ID, &user.UUID, &user.Email, &user.FirstName, &user.LastName, &user.PasswordHash, &user.Role, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &user, nil
}
