package middleware

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisLoginThrottleKeyIsolation(t *testing.T) {
	throttle := NewRedisLoginThrottle(redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"}), 5, time.Minute)
	firstFail, firstLock := throttle.keyParts("alice|127.0.0.1")
	secondFail, secondLock := throttle.keyParts("bob|127.0.0.1")
	if firstFail == secondFail || firstLock == secondLock {
		t.Fatal("throttle keys must be isolated")
	}
	_ = context.Background()
}
