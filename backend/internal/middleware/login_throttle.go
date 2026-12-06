package middleware

import (
	"net/http"
	"sync"
	"time"
)

type LoginThrottle struct {
	mu       sync.Mutex
	failures map[string]failureState
	maxFails int
	lockout  time.Duration
	now      func() time.Time
}

type failureState struct {
	count       int
	lockedUntil time.Time
}

func NewLoginThrottle(maxFails int, lockout time.Duration) *LoginThrottle {
	if maxFails <= 0 {
		maxFails = 5
	}
	if lockout <= 0 {
		lockout = 15 * time.Minute
	}
	return &LoginThrottle{failures: make(map[string]failureState), maxFails: maxFails, lockout: lockout, now: time.Now}
}

func (t *LoginThrottle) Allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.failures[key]
	if state.lockedUntil.After(t.now()) {
		return false
	}
	if !state.lockedUntil.IsZero() {
		delete(t.failures, key)
	}
	return true
}

func (t *LoginThrottle) RecordFailure(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.failures[key]
	state.count++
	if state.count >= t.maxFails {
		state.lockedUntil = t.now().Add(t.lockout)
	}
	t.failures[key] = state
}

func (t *LoginThrottle) Reset(key string) { t.mu.Lock(); defer t.mu.Unlock(); delete(t.failures, key) }

func (t *LoginThrottle) Middleware(key func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := key(r)
		if !t.Allow(id) {
			http.Error(w, "too many login attempts", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
