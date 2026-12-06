package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

type adminPolicyMock struct {
	role    string
	enabled bool
}

func (m adminPolicyMock) Role(uuid.UUID) (string, error)  { return m.role, nil }
func (m adminPolicyMock) Enabled(uuid.UUID) (bool, error) { return m.enabled, nil }
func TestAdmin2FARequiresEnrollment(t *testing.T) {
	userID := uuid.New()
	called := false
	h := Admin2FA(adminPolicyMock{role: "admin"}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodGet, "/admin", nil).WithContext(context.WithValue(context.Background(), UserIDContextKey, userID))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || called {
		t.Fatalf("status=%d called=%v", w.Code, called)
	}
}
func TestAdmin2FAAllowsEnrolledAdmin(t *testing.T) {
	userID := uuid.New()
	called := false
	h := Admin2FA(adminPolicyMock{role: "admin", enabled: true}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) }))
	r := httptest.NewRequest(http.MethodGet, "/admin", nil).WithContext(context.WithValue(context.Background(), UserIDContextKey, userID))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent || !called {
		t.Fatalf("status=%d called=%v", w.Code, called)
	}
}
