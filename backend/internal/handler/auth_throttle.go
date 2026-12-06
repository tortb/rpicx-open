package handler

import (
	"context"
	"net/http"

	"github.com/rpicx-open/backend/internal/auth"
)

type contextLoginThrottle struct{ value LoginThrottle }

func (t contextLoginThrottle) Allow(ctx context.Context, key string) bool {
	return t.value.Allow(ctx, key)
}
func (t contextLoginThrottle) RecordFailure(ctx context.Context, key string) {
	t.value.RecordFailure(ctx, key)
}
func (t contextLoginThrottle) Reset(ctx context.Context, key string) { t.value.Reset(ctx, key) }
func NewAuthHandlerWithThrottle(service *auth.Service, throttle LoginThrottle) *AuthHandler {
	return &AuthHandler{SecurityReporter: &SecurityReporter{service: service, throttle: contextLoginThrottle{value: throttle}}}
}

var _ http.Handler
