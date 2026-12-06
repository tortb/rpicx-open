package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// PendingIdentityStore 暂存"已通过第三方授权、但尚未确定邮箱"的身份（微信/QQ 不返回邮箱）。
// 回调时生成一次性 token 并跳转前端完成注册页，用户补充并验证邮箱后再落库。
type PendingIdentityStore interface {
	SavePending(token string, identity ExternalIdentity) error
	ConsumePending(token string) (ExternalIdentity, error)
}

type RedisPendingIdentityStore struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
}

func NewRedisPendingIdentityStore(client *redis.Client, prefix string, ttl time.Duration) (*RedisPendingIdentityStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = "rpicx:oauth:pending:"
	}
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	return &RedisPendingIdentityStore{client: client, prefix: prefix, ttl: ttl}, nil
}

func (s *RedisPendingIdentityStore) SavePending(token string, identity ExternalIdentity) error {
	if strings.TrimSpace(token) == "" || identity.Provider == "" || identity.ProviderID == "" {
		return ErrInvalidState
	}
	data, _ := json.Marshal(identity)
	return s.client.Set(context.Background(), s.prefix+token, data, s.ttl).Err()
}

func (s *RedisPendingIdentityStore) ConsumePending(token string) (ExternalIdentity, error) {
	if strings.TrimSpace(token) == "" {
		return ExternalIdentity{}, ErrInvalidState
	}
	ctx := context.Background()
	data, err := s.client.Get(ctx, s.prefix+token).Bytes()
	if err != nil {
		return ExternalIdentity{}, ErrInvalidState
	}
	_ = s.client.Del(ctx, s.prefix+token).Err()
	var identity ExternalIdentity
	if err := json.Unmarshal(data, &identity); err != nil || identity.Provider == "" || identity.ProviderID == "" {
		return ExternalIdentity{}, ErrInvalidState
	}
	return identity, nil
}
