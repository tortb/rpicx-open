package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestRequire2FABlocksRequiredRoleWithoutEnrollment(t *testing.T) {
	userID := uuid.New()
	called := false
	handler := Require2FA(TwoFactorPolicy{AllowedRoles: map[string]bool{"admin": true}, RoleLookup: func(uuid.UUID) (string, error) { return "admin", nil }, EnabledLookup: func(uuid.UUID) (bool, error) { return false, nil }}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodGet, "/admin", nil).WithContext(context.WithValue(context.Background(), UserIDContextKey, userID))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || called {
		t.Fatalf("status=%d called=%v", w.Code, called)
	}
}

// 普通用户（admin/super_admin 之外的角色）必须被拒绝，即使其已启用 2FA。
func TestRequire2FADeniesRoleOutsideAllowlist(t *testing.T) {
	userID := uuid.New()
	called := false
	handler := Require2FA(TwoFactorPolicy{AllowedRoles: map[string]bool{"admin": true, "super_admin": true}, RoleLookup: func(uuid.UUID) (string, error) { return "user", nil }, EnabledLookup: func(uuid.UUID) (bool, error) { return true, nil }}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodGet, "/admin", nil).WithContext(context.WithValue(context.Background(), UserIDContextKey, userID))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || called {
		t.Fatalf("status=%d called=%v", w.Code, called)
	}
}
