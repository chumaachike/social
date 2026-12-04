package repository

import (
	"context"
	"database/sql"
	"time"
)

func NewMockRepository() Repository {
	return Repository{
		User: &MockUser{},
	}
}

type MockUser struct{}

func (m *MockUser) Create(context.Context, *sql.Tx, *User) error {
	return nil
}

func (m *MockUser) GetByID(context.Context, int64) (*User, error) {
	return &User{}, nil
}

func (m *MockUser) CreateAndInvite(context.Context, *User, string, time.Duration) error {
	return nil
}

func (m *MockUser) Activate(context.Context, string) error {
	return nil
}

func (m *MockUser) DeleteUserAndInvite(context.Context, int64) error {
	return nil
}

func (m *MockUser) GetByEmail(context.Context, string) (*User, error) {
	return &User{}, nil
}
