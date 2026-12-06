package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisLoginThrottle struct {
	client   *redis.Client
	prefix   string
	maxFails int
	lockout  time.Duration
	// fallback 在 Redis 不可用时接管限流，避免 fail-open 让密码喷洒在
	// 故障窗口内畅通（审查信息项）。进程内计数，多实例不共享，仅作兜底。
	fallback *LoginThrottle
	// onLock/onUnlock 在「刚刚进入锁定」与「锁定被清除」的边沿各触发一次（S-67 要求
	// 账号锁定/解锁留痕）。只在 login:account:* 维度的键上回调，其余键静默跳过。
	onLock   func(ctx context.Context, dimension, accountHash string)
	onUnlock func(ctx context.Context, dimension, accountHash string)
}

var recordFailureScript = redis.NewScript(`local count = redis.call('INCR', KEYS[1]); if count == 1 then redis.call('EXPIRE', KEYS[1], ARGV[1]) end; if count >= tonumber(ARGV[2]) then redis.call('SET', KEYS[2], '1', 'EX', ARGV[1]); redis.call('DEL', KEYS[1]); return 1 end; return 0`)
var resetThrottleScript = redis.NewScript(`redis.call('DEL', KEYS[1], KEYS[2]); return 1`)

func NewRedisLoginThrottle(client *redis.Client, maxFails int, lockout time.Duration) *RedisLoginThrottle {
	if maxFails <= 0 {
		maxFails = 5
	}
	if lockout <= 0 {
		lockout = 15 * time.Minute
	}
	return &RedisLoginThrottle{client: client, prefix: "rpicx:login-throttle:", maxFails: maxFails, lockout: lockout, fallback: NewLoginThrottle(maxFails, lockout)}
}
func (t *RedisLoginThrottle) keyParts(key string) (string, string) {
	sum := sha256.Sum256([]byte(key))
	encoded := hex.EncodeToString(sum[:])
	return t.prefix + "fail:" + encoded, t.prefix + "lock:" + encoded
}

// SetObservers 注入锁定/解锁的边沿回调（由装配层接审计）。
func (t *RedisLoginThrottle) SetObservers(onLock, onUnlock func(ctx context.Context, dimension, accountHash string)) {
	t.onLock, t.onUnlock = onLock, onUnlock
}

// describeThrottleKey 只认登录账号维度的键，并把账号脱敏成不可逆短标识：
// 锁定事件会长期留存，写邮箱明文等于把 PII 塞进审计日志。
func describeThrottleKey(key string) (dimension, accountHash string, ok bool) {
	const prefix = "login:account:"
	if !strings.HasPrefix(key, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(key, prefix)
	dimension = "account"
	if account, _, found := strings.Cut(rest, "|"); found {
		rest, dimension = account, "account_ip"
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(rest))))
	return dimension, hex.EncodeToString(sum[:8]), true
}

func (t *RedisLoginThrottle) Allow(ctx context.Context, key string) bool {
	_, lockKey := t.keyParts(key)
	n, err := t.client.Exists(ctx, lockKey).Result()
	if err != nil {
		return t.fallback.Allow(key)
	}
	return n == 0
}
func (t *RedisLoginThrottle) RecordFailure(ctx context.Context, key string) {
	failKey, lockKey := t.keyParts(key)
	locked, err := recordFailureScript.Run(ctx, t.client, []string{failKey, lockKey}, int(t.lockout/time.Second), t.maxFails).Int()
	if err != nil {
		t.fallback.RecordFailure(key)
		return
	}
	if locked != 1 || t.onLock == nil {
		return
	}
	if dimension, accountHash, ok := describeThrottleKey(key); ok {
		t.onLock(ctx, dimension, accountHash)
	}
}
func (t *RedisLoginThrottle) Reset(ctx context.Context, key string) {
	failKey, lockKey := t.keyParts(key)
	// 先看锁定是否真的存在：只有「从锁定到解锁」这个边沿才留痕，普通成功登录不刷审计。
	wasLocked, existsErr := t.client.Exists(ctx, lockKey).Result()
	if existsErr != nil {
		t.fallback.Reset(key)
		return
	}
	if _, err := resetThrottleScript.Run(ctx, t.client, []string{failKey, lockKey}).Result(); err != nil {
		t.fallback.Reset(key)
		return
	}
	if wasLocked == 0 || t.onUnlock == nil {
		return
	}
	if dimension, accountHash, ok := describeThrottleKey(key); ok {
		t.onUnlock(ctx, dimension, accountHash)
	}
}
