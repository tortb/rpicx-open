package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLoginThrottleLocksAfterFiveFailures(t *testing.T) {
	throttle := NewLoginThrottle(5, 15*time.Minute)
	for i := 0; i < 4; i++ {
		throttle.RecordFailure("user|ip")
	}
	if !throttle.Allow("user|ip") {
		t.Fatal("should allow before fifth failure")
	}
	throttle.RecordFailure("user|ip")
	if throttle.Allow("user|ip") {
		t.Fatal("should lock after fifth failure")
	}
	throttle.Reset("user|ip")
	if !throttle.Allow("user|ip") {
		t.Fatal("reset should unlock")
	}
}

func TestLoginThrottleMiddlewareReturns429(t *testing.T) {
	throttle := NewLoginThrottle(1, time.Minute)
	throttle.RecordFailure("key")
	handler := throttle.Middleware(func(*http.Request) string { return "key" }, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next should not be called") }))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", nil))
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d", recorder.Code)
	}
}
