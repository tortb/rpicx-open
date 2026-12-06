package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	uuid "github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ErrInvalidLoginTicket = errors.New("invalid login ticket")

// LoginTicket 是一次性登录凭据：OAuth 回调不再通过 URL 直接传递令牌，
// 而是以短时一次性 ticket 换取，避免令牌出现在浏览器历史 / 访问日志 / Referer。
// Spec 12 之后 ticket 里**不再有令牌**（此前 refresh token 明文进 Redis）：
// 只带 user_id，令牌在换取那一刻才由认证服务签发并写进 HttpOnly Cookie。
type LoginTicket struct {
	UserID uuid.UUID `json:"user_id"`
}

type LoginTicketStore interface {
	SaveTicket(ticket string, value LoginTicket) error
	ConsumeTicket(ticket string) (LoginTicket, error)
}

type RedisLoginTicketStore struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
}

func NewRedisLoginTicketStore(client *redis.Client, prefix string, ttl time.Duration) (*RedisLoginTicketStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = "rpicx:oauth:ticket:"
	}
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	return &RedisLoginTicketStore{client: client, prefix: prefix, ttl: ttl}, nil
}

func (s *RedisLoginTicketStore) SaveTicket(ticket string, value LoginTicket) error {
	if strings.TrimSpace(ticket) == "" || value.UserID == uuid.Nil {
		return ErrInvalidLoginTicket
	}
	data, _ := json.Marshal(value)
	return s.client.Set(context.Background(), s.prefix+ticket, data, s.ttl).Err()
}

func (s *RedisLoginTicketStore) ConsumeTicket(ticket string) (LoginTicket, error) {
	if strings.TrimSpace(ticket) == "" {
		return LoginTicket{}, ErrInvalidLoginTicket
	}
	ctx := context.Background()
	// GETDEL 原子消费：同一 ticket 在并发请求下也只能兑换一次（审查低危 L1）。
	data, err := s.client.GetDel(ctx, s.prefix+ticket).Bytes()
	if err != nil {
		return LoginTicket{}, ErrInvalidLoginTicket
	}
	var value LoginTicket
	if err := json.Unmarshal(data, &value); err != nil || value.UserID == uuid.Nil {
		return LoginTicket{}, ErrInvalidLoginTicket
	}
	return value, nil
}
