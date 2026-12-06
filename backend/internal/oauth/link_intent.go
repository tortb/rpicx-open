package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// LinkIntentStore records that an OAuth authorize flow was started from the
// "绑定第三方登录" entry (authenticated user), so the callback binds the
// returned identity to that user instead of logging in.
type LinkIntentStore interface {
	SaveLink(state string, userID uuid.UUID) error
	ConsumeLink(state string) (uuid.UUID, bool)
}

type redisLinkIntent struct {
	UserID uuid.UUID `json:"user_id"`
}

type RedisLinkIntentStore struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
}

func NewRedisLinkIntentStore(client *redis.Client, prefix string, ttl time.Duration) (*RedisLinkIntentStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = "rpicx:oauth:link:"
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &RedisLinkIntentStore{client: client, prefix: prefix, ttl: ttl}, nil
}

func (s *RedisLinkIntentStore) SaveLink(state string, userID uuid.UUID) error {
	if strings.TrimSpace(state) == "" || userID == uuid.Nil {
		return ErrInvalidState
	}
	data, _ := json.Marshal(redisLinkIntent{UserID: userID})
	return s.client.Set(context.Background(), s.prefix+state, data, s.ttl).Err()
}

func (s *RedisLinkIntentStore) ConsumeLink(state string) (uuid.UUID, bool) {
	if strings.TrimSpace(state) == "" {
		return uuid.Nil, false
	}
	ctx := context.Background()
	data, err := s.client.Get(ctx, s.prefix+state).Bytes()
	if err != nil {
		return uuid.Nil, false
	}
	_ = s.client.Del(ctx, s.prefix+state).Err()
	var value redisLinkIntent
	if err := json.Unmarshal(data, &value); err != nil || value.UserID == uuid.Nil {
		return uuid.Nil, false
	}
	return value.UserID, true
}
