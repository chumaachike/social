package repository

import (
	"context"
	"database/sql"
	"errors"
)

type Role struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Level       int8   `json:"level"`
	Description string `json:"description"`
}

type RoleRepository struct {
	db *sql.DB
}

func (r RoleRepository) GetByName(ctx context.Context, rolename string) (*Role, error) {
	query := `
		SELECT id, name, level, description FROM roles WHERE name = $1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var role Role
	err := r.db.QueryRowContext(ctx, query, rolename).Scan(
		&role.ID,
		&role.Name,
		&role.Level,
		&role.Description,
	)
	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}
	return &role, nil
}
