package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type redisChallenge struct {
	UserID uuid.UUID `json:"user_id"`
}
type RedisMFAChallengeStore struct {
	client *redis.Client
	prefix string
}

func NewRedisMFAChallengeStore(client *redis.Client, prefix string) (*RedisMFAChallengeStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	if prefix == "" {
		prefix = "rpicx:mfa:challenge:"
	}
	return &RedisMFAChallengeStore{client: client, prefix: prefix}, nil
}
func (s *RedisMFAChallengeStore) SaveChallenge(challenge string, userID uuid.UUID, ttl time.Duration) error {
	data, _ := json.Marshal(redisChallenge{UserID: userID})
	return s.client.Set(context.Background(), s.prefix+challenge, data, ttl).Err()
}
func (s *RedisMFAChallengeStore) ConsumeChallenge(challenge string) (uuid.UUID, error) {
	ctx := context.Background()
	// GETDEL 原子消费，避免并发请求重复兑换同一 challenge（审查低危 L1）。
	data, err := s.client.GetDel(ctx, s.prefix+challenge).Bytes()
	if err != nil {
		return uuid.Nil, ErrInvalidChallenge
	}
	var value redisChallenge
	if err := json.Unmarshal(data, &value); err != nil || value.UserID == uuid.Nil {
		return uuid.Nil, ErrInvalidChallenge
	}
	return value.UserID, nil
}
