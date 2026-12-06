package middleware

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// RedisTOTPReplayGuard 用 Redis SETNX 记录「用户 + TOTP 时间步」的占用：
// 同一个 6 位验证码在同一时间窗口（±1 步）内只允许成功使用一次。
// 键的 TTL 覆盖整个可接受窗口（3 步 = 90s），过期后自然消失。
type RedisTOTPReplayGuard struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisTOTPReplayGuard(client *redis.Client) *RedisTOTPReplayGuard {
	return &RedisTOTPReplayGuard{client: client, ttl: 90 * time.Second}
}

// Claim 在时间步首次出现时返回 true。Redis 故障时放行（fail-open）：
// TOTP 本身已验证通过，重放窗口只有数十秒，不应让限流存储故障
// 把全部 MFA 登录锁死。
func (g *RedisTOTPReplayGuard) Claim(userID uuid.UUID, step int64) bool {
	if g == nil || g.client == nil {
		return true
	}
	key := fmt.Sprintf("rpicx:totp-used:%s:%d", userID.String(), step)
	ok, err := g.client.SetNX(context.Background(), key, 1, g.ttl).Result()
	if err != nil {
		return true
	}
	return ok
}
