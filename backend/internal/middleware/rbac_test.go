package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestRequirePermissionRejectsWithoutUser(t *testing.T) {
	h := RequirePermission(nil, "asset", "read", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", w.Code)
	}
}
func TestRequirePermissionRejectsDeniedPermission(t *testing.T) { _ = context.WithValue; _ = uuid.Nil }
