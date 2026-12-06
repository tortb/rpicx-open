package middleware

import (
	"context"
	"testing"
	"time"
)

func TestRateLimiterWithoutRedisFailsOpenForLocalUnitUse(t *testing.T) {
	limiter := NewRateLimiter(nil, 1, time.Minute)
	if !limiter.Allow(context.Background(), "user") {
		t.Fatal("nil Redis should not break local request path")
	}
}
