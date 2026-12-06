package oauth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisStateStore struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
}

func NewRedisStateStore(client *redis.Client, prefix string, ttl time.Duration) (*RedisStateStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = "rpicx:oauth:state:"
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &RedisStateStore{client: client, prefix: prefix, ttl: ttl}, nil
}

func (s *RedisStateStore) key(state string) string { return s.prefix + state }
func (s *RedisStateStore) SaveState(state, verifier string) error {
	if strings.TrimSpace(state) == "" || strings.TrimSpace(verifier) == "" {
		return ErrInvalidState
	}
	return s.client.Set(context.Background(), s.key(state), verifier, s.ttl).Err()
}
func (s *RedisStateStore) ConsumeState(state string) (string, error) {
	if strings.TrimSpace(state) == "" {
		return "", ErrInvalidState
	}
	ctx := context.Background()
	// GETDEL 原子消费：GET+DEL 两步之间并发请求可读到同一 state（审查低危 L1）。
	value, err := s.client.GetDel(ctx, s.key(state)).Result()
	if err != nil {
		return "", ErrInvalidState
	}
	return value, nil
}
