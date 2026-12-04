package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/chumaachike/social/internal/repository"
	"github.com/go-redis/redis/v8"
)

var UserExpTime = time.Minute

type UserStore struct {
	rdb *redis.Client
}

func (s *UserStore) Get(ctx context.Context, userID int64) (*repository.User, error) {
	cacheKey := fmt.Sprintf("user-%v", userID)
	data, err := s.rdb.Get(ctx, cacheKey).Result()
	if err != nil {
		switch {
		case errors.Is(redis.Nil, err):
			return nil, nil
		default:
			return nil, err
		}
	}

	var user repository.User
	if data != "" {
		err := json.Unmarshal([]byte(data), &user)
		if err != nil {
			return nil, err
		}
	}
	return &user, nil
}

func (s *UserStore) Set(ctx context.Context, user *repository.User) error {
	if user == nil || user.ID == 0 {
		return fmt.Errorf("cannot store empty user")
	}
	cachekey := fmt.Sprintf("user-%v", user.ID)

	json, err := json.Marshal(user)
	if err != nil {
		return err
	}
	return s.rdb.SetEX(ctx, cachekey, json, UserExpTime).Err()
}
