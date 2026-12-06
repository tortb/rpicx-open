package urlban

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisCache 把共享的 redis.Client 适配成 Cache（所有节点共读的那一层）。
// redis.Nil 表示「键不存在」，不向业务层冒泡成错误。
//
// API 进程与 worker 进程都会写封禁（审核自动封禁发生在 worker），两边必须走同一个
// 共享缓存，否则 worker 写入的封禁不会让网关快照失效（Spec 17-1 的多节点同步要求）。
type RedisCache struct{ Client *redis.Client }

func (c RedisCache) Get(ctx context.Context, key string) (string, error) {
	if c.Client == nil {
		return "", nil
	}
	value, err := c.Client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return value, err
}

func (c RedisCache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if c.Client == nil {
		return nil
	}
	return c.Client.Set(ctx, key, value, ttl).Err()
}

func (c RedisCache) Del(ctx context.Context, keys ...string) error {
	if c.Client == nil || len(keys) == 0 {
		return nil
	}
	return c.Client.Del(ctx, keys...).Err()
}
