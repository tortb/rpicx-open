package middleware

import (
	"context"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

type RateLimiter struct {
	client *redis.Client
	prefix string
	limit  int64
	window time.Duration
}

func NewRateLimiter(client *redis.Client, limit int64, window time.Duration) *RateLimiter {
	if limit <= 0 {
		limit = 60
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{client: client, prefix: "rpicx:rate:", limit: limit, window: window}
}

// Named 返回使用独立 Redis 键空间的限流器副本。
// 不同路由组的限流键若相同（例如都是 "ip:1.2.3.4"），会共用同一个计数器，
// 导致相互干扰（严格的 5/分钟 会被宽松的 20/分钟 提前耗尽）；用 Named 隔离命名空间。
func (l *RateLimiter) Named(name string) *RateLimiter {
	clone := *l
	clone.prefix = l.prefix + name + ":"
	return &clone
}
func (l *RateLimiter) Allow(ctx context.Context, key string) bool {
	if l == nil || l.client == nil {
		return true
	}
	now := time.Now().UnixNano()
	bucket := now / l.window.Nanoseconds()
	redisKey := l.prefix + key + ":" + time.Unix(0, bucket*l.window.Nanoseconds()).UTC().Format("20060102150405")
	count, err := l.client.Incr(ctx, redisKey).Result()
	if err != nil {
		return false
	}
	if count == 1 {
		_ = l.client.Expire(ctx, redisKey, l.window).Err()
	}
	return count <= l.limit
}
func (l *RateLimiter) Middleware(key func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.Allow(r.Context(), key(r)) {
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
