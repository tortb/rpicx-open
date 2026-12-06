package middleware

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisLoginThrottleScriptsAgainstRedis(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis unavailable: %v", err)
	}
	defer client.Close()
	throttle := NewRedisLoginThrottle(client, 2, time.Minute)
	key := "integration|127.0.0.1"
	throttle.Reset(ctx, key)
	throttle.RecordFailure(ctx, key)
	if !throttle.Allow(ctx, key) {
		t.Fatal("first failure must remain allowed")
	}
	throttle.RecordFailure(ctx, key)
	if throttle.Allow(ctx, key) {
		t.Fatal("threshold failure must lock")
	}
	throttle.Reset(ctx, key)
	if !throttle.Allow(ctx, key) {
		t.Fatal("reset must unlock")
	}
}
