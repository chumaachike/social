package cache

import (
	"context"

	"github.com/chumaachike/social/internal/repository"
	"github.com/go-redis/redis/v8"
)

type UserStore struct {
	rdb *redis.Client
}

func (s *UserStore) Get(ctx context.Context, userID int64) (*repository.User, error) {

}

func (s *UserStore) Set(ctx context.Context, userId int64) error {

}
