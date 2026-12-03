package cache

import (
	"context"

	"github.com/chumaachike/social/internal/repository"
	"github.com/go-redis/redis/v8"
)

type Storage struct {
	User interface {
		Get(context.Context, int64) (*repository.User, error)
		Set(context.Context, *repository.User) error
	}
}

func NewRedisStorage(rdb *redis.Client) Storage {
	return Storage{
		User: &UserStore{rdb: rdb},
	}
}
