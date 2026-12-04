package cache

import (
	"context"

	"github.com/chumaachike/social/internal/repository"
)

func NewMockStore() Storage {
	return Storage{
		User: &MockUser{},
	}
}

type MockUser struct{}

func (m MockUser) Get(context.Context, int64) (*repository.User, error) {
	return nil, nil
}

func (m MockUser) Set(context.Context, *repository.User) error {
	return nil
}
